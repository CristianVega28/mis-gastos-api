package httpapi

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/misgastos/backend/internal/core/domain"
	"github.com/misgastos/backend/internal/core/ports"
)

type dateBody struct {
	Date string `json:"date"`
}

func (s *Server) routes(r *gin.Engine) {
	api := r.Group("/api")

	api.GET("/health", func(c *gin.Context) {
		if err := s.ping(c.Request.Context()); err != nil {
			c.JSON(http.StatusServiceUnavailable, errorBody{Error: "base de datos no disponible"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// ─── Autenticación (pública) ───────────────────────────────────────────
	type credentials struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Name     string `json:"name"`
	}
	api.POST("/auth/register", handle(func(c *gin.Context) (any, error) {
		in, err := bind[credentials](c)
		if err != nil {
			return nil, err
		}
		return s.svc.Auth.Register(c.Request.Context(), in.Email, in.Password, in.Name)
	}))
	api.POST("/auth/login", handle(func(c *gin.Context) (any, error) {
		in, err := bind[credentials](c)
		if err != nil {
			return nil, err
		}
		return s.svc.Auth.Login(c.Request.Context(), in.Email, in.Password)
	}))

	// Todo lo de aquí abajo requiere sesión.
	auth := api.Group("", s.requireAuth())

	auth.GET("/auth/me", handle(func(c *gin.Context) (any, error) {
		return s.svc.Auth.Me(c.Request.Context(), userID(c))
	}))

	// ─── Personas ──────────────────────────────────────────────────────────
	people := auth.Group("/people")
	people.GET("", handle(func(c *gin.Context) (any, error) {
		return s.svc.People.List(c.Request.Context(), userID(c))
	}))
	people.GET("/balances", handle(func(c *gin.Context) (any, error) {
		return s.svc.People.Balances(c.Request.Context(), userID(c))
	}))
	people.GET("/:id", handle(func(c *gin.Context) (any, error) {
		id, err := pathID(c)
		if err != nil {
			return nil, err
		}
		return s.svc.People.Detail(c.Request.Context(), userID(c), id)
	}))
	people.POST("", handle(create(s.svc.People.Save)))
	people.PUT("/:id", handle(update(s.svc.People.Save)))
	people.DELETE("/:id", handle(remove(s.svc.People.Delete)))
	people.POST("/:id/settle-splits", handle(func(c *gin.Context) (any, error) {
		id, err := pathID(c)
		if err != nil {
			return nil, err
		}
		body, err := bind[dateBody](c)
		if err != nil {
			return nil, err
		}
		return nil, s.svc.People.MarkAllSplitsPaid(c.Request.Context(), userID(c), id, body.Date)
	}))
	auth.PATCH("/splits/:id", handle(func(c *gin.Context) (any, error) {
		id, err := pathID(c)
		if err != nil {
			return nil, err
		}
		body, err := bind[struct {
			Paid bool   `json:"paid"`
			Date string `json:"date"`
		}](c)
		if err != nil {
			return nil, err
		}
		return nil, s.svc.People.SetSplitPaid(c.Request.Context(), userID(c), id, body.Paid, body.Date)
	}))

	// ─── Categorías ────────────────────────────────────────────────────────
	categories := auth.Group("/categories")
	categories.GET("", handle(func(c *gin.Context) (any, error) {
		return s.svc.Categories.List(c.Request.Context(), userID(c))
	}))
	categories.POST("", handle(create(s.svc.Categories.Save)))
	categories.PUT("/:id", handle(update(s.svc.Categories.Save)))
	categories.DELETE("/:id", handle(remove(s.svc.Categories.Delete)))

	// ─── Cuentas ───────────────────────────────────────────────────────────
	accounts := auth.Group("/accounts")
	accounts.GET("", handle(func(c *gin.Context) (any, error) {
		return s.svc.Accounts.Summaries(c.Request.Context(), userID(c), month(c))
	}))
	accounts.GET("/:id", handle(func(c *gin.Context) (any, error) {
		id, err := pathID(c)
		if err != nil {
			return nil, err
		}
		return s.svc.Accounts.Detail(c.Request.Context(), userID(c), id, month(c))
	}))
	accounts.POST("", handle(create(s.svc.Accounts.Save)))
	accounts.PUT("/:id", handle(update(s.svc.Accounts.Save)))
	accounts.DELETE("/:id", handle(remove(s.svc.Accounts.Delete)))
	accounts.POST("/:id/payments", handle(func(c *gin.Context) (any, error) {
		cardID, err := pathID(c)
		if err != nil {
			return nil, err
		}
		in, err := bind[ports.CardPaymentInput](c)
		if err != nil {
			return nil, err
		}
		id, err := s.svc.Accounts.PayCard(c.Request.Context(), userID(c), cardID, in)
		return idBody{ID: id}, err
	}))
	auth.DELETE("/payments/:id", handle(remove(s.svc.Accounts.DeleteDeposit)))
	// Entrada antigua (apps anteriores a los ingresos con pantalla propia).
	accounts.POST("/:id/deposits", handle(createChild(s.svc.Accounts.AddDeposit)))
	auth.DELETE("/deposits/:id", handle(remove(s.svc.Accounts.DeleteDeposit)))

	// ─── Ingresos ──────────────────────────────────────────────────────────
	incomes := auth.Group("/incomes")
	incomes.GET("", handle(func(c *gin.Context) (any, error) {
		return s.svc.Accounts.Incomes(c.Request.Context(), userID(c), month(c))
	}))
	incomes.GET("/:id", handle(func(c *gin.Context) (any, error) {
		id, err := pathID(c)
		if err != nil {
			return nil, err
		}
		return s.svc.Accounts.GetIncome(c.Request.Context(), userID(c), id)
	}))
	incomes.POST("", handle(create(s.svc.Accounts.SaveIncome)))
	incomes.PUT("/:id", handle(update(s.svc.Accounts.SaveIncome)))
	incomes.DELETE("/:id", handle(remove(s.svc.Accounts.DeleteDeposit)))
	// La app lo llama al abrirse con su fecha de hoy: registra como gasto los
	// ingresos guardados cuyo día ya llegó.
	auth.POST("/reserves/settle", handle(func(c *gin.Context) (any, error) {
		body, err := bind[dateBody](c)
		if err != nil {
			return nil, err
		}
		n, err := s.svc.Accounts.SettleReserves(c.Request.Context(), userID(c), body.Date)
		return gin.H{"settled": n}, err
	}))

	// ─── Gastos ────────────────────────────────────────────────────────────
	expenses := auth.Group("/expenses")
	expenses.GET("", handle(func(c *gin.Context) (any, error) {
		return s.svc.Expenses.Month(c.Request.Context(), userID(c), month(c))
	}))
	expenses.GET("/:id", handle(func(c *gin.Context) (any, error) {
		id, err := pathID(c)
		if err != nil {
			return nil, err
		}
		return s.svc.Expenses.Get(c.Request.Context(), userID(c), id)
	}))
	expenses.POST("", handle(create(s.svc.Expenses.Save)))
	expenses.PUT("/:id", handle(update(s.svc.Expenses.Save)))
	expenses.DELETE("/:id", handle(remove(s.svc.Expenses.Delete)))
	expenses.POST("/copy-recurring", handle(func(c *gin.Context) (any, error) {
		body, err := bind[struct {
			From string `json:"from"`
			To   string `json:"to"`
		}](c)
		if err != nil {
			return nil, err
		}
		n, err := s.svc.Expenses.CopyRecurring(c.Request.Context(), userID(c), body.From, body.To)
		return gin.H{"created": n}, err
	}))

	// ─── Deudas ────────────────────────────────────────────────────────────
	debts := auth.Group("/debts")
	debts.GET("", handle(func(c *gin.Context) (any, error) {
		return s.svc.Debts.List(c.Request.Context(), userID(c))
	}))
	debts.GET("/:id", handle(func(c *gin.Context) (any, error) {
		id, err := pathID(c)
		if err != nil {
			return nil, err
		}
		return s.svc.Debts.Detail(c.Request.Context(), userID(c), id)
	}))
	debts.POST("", handle(create(s.svc.Debts.Save)))
	debts.PUT("/:id", handle(update(s.svc.Debts.Save)))
	debts.DELETE("/:id", handle(remove(s.svc.Debts.Delete)))
	debts.POST("/:id/payments", handle(createChild(s.svc.Debts.AddPayment)))
	debts.POST("/:id/settle", handle(func(c *gin.Context) (any, error) {
		id, err := pathID(c)
		if err != nil {
			return nil, err
		}
		body, err := bind[dateBody](c)
		if err != nil {
			return nil, err
		}
		return nil, s.svc.Debts.Settle(c.Request.Context(), userID(c), id, body.Date)
	}))
	auth.DELETE("/debt-payments/:id", handle(remove(s.svc.Debts.DeletePayment)))

	// ─── Cronograma ────────────────────────────────────────────────────────
	auth.GET("/schedule", handle(func(c *gin.Context) (any, error) {
		return s.svc.Schedule.Month(c.Request.Context(), userID(c), month(c))
	}))
	scheduled := auth.Group("/scheduled-payments")
	scheduled.GET("", handle(func(c *gin.Context) (any, error) {
		return s.svc.Schedule.List(c.Request.Context(), userID(c))
	}))
	scheduled.POST("", handle(create(s.svc.Schedule.Save)))
	scheduled.PUT("/:id", handle(update(s.svc.Schedule.Save)))
	scheduled.DELETE("/:id", handle(remove(s.svc.Schedule.Delete)))
	scheduled.POST("/:id/pay", handle(func(c *gin.Context) (any, error) {
		id, err := pathID(c)
		if err != nil {
			return nil, err
		}
		body, err := bind[dateBody](c)
		if err != nil {
			return nil, err
		}
		expenseID, err := s.svc.Schedule.MarkPaid(c.Request.Context(), userID(c), id, body.Date)
		return gin.H{"expenseId": expenseID}, err
	}))

	// ─── Estadísticas ──────────────────────────────────────────────────────
	stats := auth.Group("/stats")
	stats.GET("/monthly", handle(func(c *gin.Context) (any, error) {
		count, err := strconv.Atoi(c.DefaultQuery("count", "6"))
		if err != nil {
			return nil, domain.Invalid("count", "debe ser un número")
		}
		return s.svc.Stats.MonthlyTotals(c.Request.Context(), userID(c), month(c), count, currency(c))
	}))
	stats.GET("/categories", handle(func(c *gin.Context) (any, error) {
		return s.svc.Stats.Categories(c.Request.Context(), userID(c), month(c), currency(c))
	}))
	stats.GET("/people", handle(func(c *gin.Context) (any, error) {
		return s.svc.Stats.People(c.Request.Context(), userID(c), month(c), currency(c))
	}))

	// ─── Respaldo ──────────────────────────────────────────────────────────
	auth.GET("/backup", handle(func(c *gin.Context) (any, error) {
		b, err := s.svc.Backup.Export(c.Request.Context(), userID(c))
		if err != nil {
			return nil, err
		}
		return toBackupFile(b), nil
	}))
	auth.POST("/backup", handle(func(c *gin.Context) (any, error) {
		file, err := bindLimit[backupFile](c, 50<<20)
		if err != nil {
			return nil, err
		}
		b, err := file.toDomain()
		if err != nil {
			return nil, err
		}
		if err := s.svc.Backup.Import(c.Request.Context(), userID(c), b); err != nil {
			return nil, err
		}
		return gin.H{"expenses": len(b.Expenses), "debts": len(b.Debts)}, nil
	}))
}

// ─── Handlers genéricos de CRUD ────────────────────────────────────────────

type handlerFn = func(c *gin.Context) (any, error)

func create[In any](save func(context.Context, int64, *int64, In) (int64, error)) handlerFn {
	return func(c *gin.Context) (any, error) {
		in, err := bind[In](c)
		if err != nil {
			return nil, err
		}
		id, err := save(c.Request.Context(), userID(c), nil, in)
		return idBody{ID: id}, err
	}
}

func update[In any](save func(context.Context, int64, *int64, In) (int64, error)) handlerFn {
	return func(c *gin.Context) (any, error) {
		id, err := pathID(c)
		if err != nil {
			return nil, err
		}
		in, err := bind[In](c)
		if err != nil {
			return nil, err
		}
		_, err = save(c.Request.Context(), userID(c), &id, in)
		return idBody{ID: id}, err
	}
}

func remove(del func(ctx context.Context, userID, id int64) error) handlerFn {
	return func(c *gin.Context) (any, error) {
		id, err := pathID(c)
		if err != nil {
			return nil, err
		}
		return nil, del(c.Request.Context(), userID(c), id)
	}
}

// createChild crea un registro bajo el padre de la ruta (ingreso de una cuenta, abono de una deuda).
func createChild(add func(ctx context.Context, userID, parentID int64, in ports.DepositInput) (int64, error)) handlerFn {
	return func(c *gin.Context) (any, error) {
		parentID, err := pathID(c)
		if err != nil {
			return nil, err
		}
		in, err := bind[ports.DepositInput](c)
		if err != nil {
			return nil, err
		}
		id, err := add(c.Request.Context(), userID(c), parentID, in)
		return idBody{ID: id}, err
	}
}
