# Mis Gastos · API

API REST en Go para la app Mis Gastos. Cada usuario tiene sus propios datos.

| Área          | Tecnología                                        |
| ------------- | ------------------------------------------------- |
| HTTP          | Gin + `gin-contrib/cors`                          |
| Base de datos | PostgreSQL 16 con GORM (`AutoMigrate` al iniciar) |
| Autenticación | bcrypt + JWT (HS256, `Authorization: Bearer`)     |

## Arquitectura hexagonal

```
cmd/api/main.go              Composition root: crea adaptadores y los inyecta en los servicios
internal/core/domain         Entidades, modelos de lectura, reglas de fechas y errores. Sin dependencias
internal/core/ports          Interfaces: casos de uso (inbound.go) y repositorios/seguridad (outbound.go)
internal/core/services       Implementación de los casos de uso
internal/adapters/httpapi    Entrada: rutas Gin, middleware, mapeo de errores, formato del respaldo
internal/adapters/postgres   Salida: modelos GORM, repositorios, consultas de agregados (SQL)
internal/adapters/security   Salida: bcrypt y JWT
```

Las dependencias apuntan hacia el núcleo: `services` solo conoce `ports` y `domain`. Gin y GORM viven en sus adaptadores, así que se pueden reemplazar sin tocar la lógica.

Las transacciones se piden con `ports.TxManager.WithinTx`; los repositorios usados con ese `ctx` participan en ella.

## Configuración

Variables de entorno. En desarrollo se leen de `.env` (plantilla: `.env.example`).

| Variable       | Por defecto | Descripción                                           |
| -------------- | ----------- | ----------------------------------------------------- |
| `DATABASE_URL` | —           | Conexión a Postgres (obligatoria)                     |
| `JWT_SECRET`   | —           | Mínimo 32 caracteres (`openssl rand -hex 32`)         |
| `PORT`         | `8080`      | Puerto HTTP                                           |
| `TOKEN_TTL`    | `720h`      | Duración de la sesión                                 |
| `CORS_ORIGINS` | `*`         | Orígenes permitidos, separados por coma               |
| `DEBUG`        | `false`     | `true`: modo debug de Gin y SQL con valores en el log |

```bash
cp .env.example .env   # completa tu usuario de Postgres y JWT_SECRET
go run ./cmd/api       # http://localhost:8080
go vet ./...
```

## Producción (VPS con Docker)

```bash
cp .env.example .env   # define POSTGRES_PASSWORD, JWT_SECRET y CORS_ORIGINS
docker compose up -d --build
```

Levanta `db` (PostgreSQL con volumen persistente) y `api`, publicada en `API_PORT` (8081 por defecto). Pon tu proxy con HTTPS delante, por ejemplo en `https://api.tu-dominio.com`. La app (repositorio `mis-gastos`) solo necesita esa URL.

## Endpoints

Todos bajo `/api`. Salvo `health`, `auth/register` y `auth/login`, requieren `Authorization: Bearer <token>`.
Los meses van como `?month=YYYY-MM` y las fechas como `YYYY-MM-DD` en la hora local del usuario.

| Método y ruta                                                                           | Qué hace                                       |
| --------------------------------------------------------------------------------------- | ---------------------------------------------- |
| `GET /health`                                                                           | Estado de la API y la base                     |
| `POST /auth/register` · `POST /auth/login` · `GET /auth/me`                             | Sesión (`{ token, expiresAt, user }`)          |
| `GET /people` · `GET /people/balances` · `GET /people/:id`                              | Personas, saldos y detalle                     |
| `POST /people` · `PUT /people/:id` · `DELETE /people/:id`                               |                                                |
| `POST /people/:id/settle-splits` · `PATCH /splits/:id`                                  | Marcar partes como pagadas                     |
| `GET/POST /categories` · `PUT/DELETE /categories/:id`                                   |                                                |
| `GET /accounts` · `GET /accounts/:id`                                                   | Saldos y movimientos                           |
| `POST /accounts` · `PUT/DELETE /accounts/:id`                                           |                                                |
| `GET /incomes` · `GET /incomes/:id` · `POST /incomes` · `PUT/DELETE /incomes/:id`       | Ingresos del mes (entran a una cuenta)         |
| `POST /reserves/settle`                                                                 | `{ date }` → `{ settled }`: registra como gasto los ingresos guardados que ya vencieron |
| `POST /accounts/:id/payments` · `DELETE /payments/:id`                                  | Pagos de tarjeta, con cuenta de origen opcional |
| `POST /accounts/:id/deposits` · `DELETE /deposits/:id`                                  | Entrada antigua de ingresos (apps anteriores)  |
| `GET /expenses` · `GET /expenses/:id`                                                   | Gastos del mes con categoría, cuenta y reparto |
| `POST /expenses` · `PUT/DELETE /expenses/:id`                                           |                                                |
| `POST /expenses/copy-recurring`                                                         | `{ from, to }` → `{ created }`                 |
| `GET /debts` · `GET /debts/:id` · `POST /debts` · `PUT/DELETE /debts/:id`               |                                                |
| `POST /debts/:id/payments` · `DELETE /debt-payments/:id` · `POST /debts/:id/settle`     | Abonos                                         |
| `GET /schedule` · `GET/POST /scheduled-payments` · `PUT/DELETE /scheduled-payments/:id` | Cronograma de pagos                            |
| `POST /scheduled-payments/:id/pay`                                                      | `{ date }` → `{ expenseId }`                   |
| `GET /stats/monthly?count=6` · `GET /stats/categories` · `GET /stats/people`            | Totales para Inicio; `?currency=PEN\|USD` (por defecto PEN) |
| `GET /backup` · `POST /backup`                                                          | Exportar / reemplazar todos los datos          |

### Monedas

Cada cuenta es en soles (`PEN`) o en dólares (`USD`), y sus gastos e ingresos llevan esa moneda; los totales nunca
mezclan monedas. Las tarjetas de crédito llevan dos saldos a la vez: `balance` (soles) y `balanceUsd` (dólares). La
deuda es el saldo en negativo, así que un consumo la sube y un pago la baja. Un pago de tarjeta puede indicar
`fromAccountId` para descontarlo de otra cuenta; si esa cuenta es de otra moneda, `fromAmountCents` dice cuánto salió
de ella. Al arrancar, `Migrate` deja los datos anteriores en soles y las tarjetas con deuda inicial 0.

### Ingresos guardados para un pago

Un ingreso a una cuenta de ahorro puede ir con `reserve: true` y `reserveDueDate`: queda `pending`, suma al saldo pero
también a `reserved` (no disponible). Cuando llega su día, el guardado se convierte en un gasto (`fromReserve`) con
esa fecha y pasa a `used`; si iba ligado a un pago del cronograma, ese pago queda pagado en su mes. Lo disparan dos
cosas, y repetirlo no duplica nada:

- Una tarea programada dentro de la API (`settleReservesLoop` en `cmd/api/main.go`, un `time.Ticker`): al arrancar y
  cada `RESERVES_INTERVAL` (15m) revisa a todos los usuarios, con la fecha de `APP_TIMEZONE` (America/Lima).
- La app, al abrirse, con `POST /reserves/settle` y su propia fecha.

Los errores responden `{ "error": "mensaje", "field": "campo" }` con 400 (validación), 401, 404, 409 (correo registrado) o 500.
