package services

import (
	"context"
	"errors"
	"net/mail"
	"strings"

	"github.com/misgastos/backend/internal/core/domain"
	"github.com/misgastos/backend/internal/core/ports"
)

var defaultCategories = []domain.Category{
	{Name: "Hogar", Icon: "home", Color: "#8B6DFF"},
	{Name: "Supermercado", Icon: "cart", Color: "#22C55E"},
	{Name: "Comida", Icon: "food", Color: "#FF7849"},
	{Name: "Transporte", Icon: "car", Color: "#2EC5FF"},
	{Name: "Luz y agua", Icon: "bolt", Color: "#FFB547"},
	{Name: "Internet", Icon: "wifi", Color: "#14B8A6"},
	{Name: "Suscripciones", Icon: "tv", Color: "#FF6B9A"},
	{Name: "Salud", Icon: "health", Color: "#F43F5E"},
	{Name: "Otros", Icon: "other", Color: "#64748B"},
}

const meColor = "#8B6DFF"

type AuthService struct {
	tx         ports.TxManager
	users      ports.UserRepository
	people     ports.PersonRepository
	categories ports.CategoryRepository
	hasher     ports.PasswordHasher
	tokens     ports.TokenIssuer
	// Hash real para comparar cuando el correo no existe, y que el tiempo de
	// respuesta no revele qué correos están registrados.
	dummyHash string
}

var _ ports.AuthService = (*AuthService)(nil)

func NewAuthService(
	tx ports.TxManager,
	users ports.UserRepository,
	people ports.PersonRepository,
	categories ports.CategoryRepository,
	hasher ports.PasswordHasher,
	tokens ports.TokenIssuer,
) *AuthService {
	dummy, _ := hasher.Hash("mis-gastos-dummy-password")
	return &AuthService{
		tx: tx, users: users, people: people, categories: categories,
		hasher: hasher, tokens: tokens, dummyHash: dummy,
	}
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// Register crea el usuario con sus categorías por defecto y la persona "Yo".
func (s *AuthService) Register(ctx context.Context, email, password, name string) (*ports.AuthResult, error) {
	email = normalizeEmail(email)
	name = strings.TrimSpace(name)
	if _, err := mail.ParseAddress(email); err != nil {
		return nil, domain.Invalid("email", "correo inválido")
	}
	if len(password) < 8 {
		return nil, domain.Invalid("password", "la contraseña debe tener al menos 8 caracteres")
	}
	hash, err := s.hasher.Hash(password)
	if err != nil {
		return nil, err
	}

	user := &domain.User{Email: email, Name: name, PasswordHash: hash}
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.users.Create(ctx, user); err != nil {
			return err
		}
		return seedUser(ctx, s.people, s.categories, user.ID)
	})
	if err != nil {
		return nil, err
	}
	return s.issue(user)
}

func seedUser(ctx context.Context, people ports.PersonRepository, categories ports.CategoryRepository, userID int64) error {
	if err := people.Save(ctx, &domain.Person{UserID: userID, Name: "Yo", Color: meColor, IsMe: true}); err != nil {
		return err
	}
	for _, c := range defaultCategories {
		c.UserID = userID
		if err := categories.Save(ctx, &c); err != nil {
			return err
		}
	}
	return nil
}

func (s *AuthService) Login(ctx context.Context, email, password string) (*ports.AuthResult, error) {
	user, err := s.users.FindByEmail(ctx, normalizeEmail(email))
	if errors.Is(err, domain.ErrNotFound) {
		s.hasher.Compare(s.dummyHash, password)
		return nil, domain.ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	if !s.hasher.Compare(user.PasswordHash, password) {
		return nil, domain.ErrInvalidCredentials
	}
	return s.issue(user)
}

func (s *AuthService) Me(ctx context.Context, userID int64) (*domain.User, error) {
	return s.users.FindByID(ctx, userID)
}

func (s *AuthService) Authenticate(token string) (int64, error) {
	return s.tokens.Verify(token)
}

func (s *AuthService) issue(user *domain.User) (*ports.AuthResult, error) {
	token, exp, err := s.tokens.Issue(user.ID)
	if err != nil {
		return nil, err
	}
	return &ports.AuthResult{Token: token, ExpiresAt: exp, User: *user}, nil
}
