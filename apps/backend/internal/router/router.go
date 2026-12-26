package router

import (
	"net/http"

	"github.com/harmansingh16/mrs/internal/handler"
	"github.com/harmansingh16/mrs/internal/middleware"
	"github.com/harmansingh16/mrs/internal/server"
	"github.com/harmansingh16/mrs/internal/service"
	"github.com/labstack/echo/v4"
	echoMiddleware "github.com/labstack/echo/v4/middleware"
	"golang.org/x/time/rate"
)

func NewRouter(s *server.Server, h *handler.Handlers, services *service.Services) *echo.Echo {
	middlewares := middleware.NewMiddlewares(s)

	router := echo.New()
	router.IPExtractor = echo.ExtractIPDirect()

	router.HTTPErrorHandler = middlewares.Global.GlobalErrorHandler

	// global middlewares
	slots := make(chan struct{}, 500)
	probe := func(c echo.Context) bool {
		switch c.Path() {
		case "/status", "/health/live", "/health/ready":
			return true
		}
		return false
	}
	router.Use(
		middleware.RequestID(),
		func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error {
				if probe(c) {
					return next(c)
				}
				if s.Ready.Load() {
					select {
					case slots <- struct{}{}:
						defer func() { <-slots }()
						return next(c)
					default:
					}
				}
				c.Response().Header().Set("Retry-After", "1")
				return echo.NewHTTPError(503)
			}
		},
		echoMiddleware.RateLimiterWithConfig(echoMiddleware.RateLimiterConfig{
			Skipper: probe, Store: echoMiddleware.NewRateLimiterMemoryStore(rate.Limit(20)),
			DenyHandler: func(c echo.Context, identifier string, err error) error {
				// Record rate limit hit metrics
				if rateLimitMiddleware := middlewares.RateLimit; rateLimitMiddleware != nil {
					rateLimitMiddleware.RecordRateLimitHit(c.Path())
				}

				s.Logger.Warn().
					Str("request_id", middleware.GetRequestID(c)).
					Str("identifier", identifier).
					Str("path", c.Path()).
					Str("method", c.Request().Method).
					Str("ip", c.RealIP()).
					Msg("rate limit exceeded")

				c.Response().Header().Set("Retry-After", "1")
				return echo.NewHTTPError(http.StatusTooManyRequests, "Rate limit exceeded")
			},
		}),
		middlewares.Global.CORS(),
		middlewares.Global.Secure(),

		middlewares.Tracing.NewRelicMiddleware(),
		middlewares.Tracing.EnhanceTracing(),
		middlewares.ContextEnhancer.EnhanceContext(),
		middlewares.Global.RequestLogger(),
		middlewares.Global.Recover(),
	)

	// register system routes
	registerSystemRoutes(router, h)

	if services != nil {
		integrations := router.Group("/api/v1/webhooks")
		integrations.POST("/clerk", handler.Clerk(s.Config.Auth.WebhookSecret, services.Auth))
		if services.Payments != nil {
			integrations.POST("/razorpay", handler.Razorpay(s.Config.Integration.RazorpayWebhookSecret, services.Payments))
		}
		if services.Payments != nil && services.Reservations != nil && services.Admission != nil {
			registerCommerceRoutes(router.Group("/api/v1", middlewares.Auth.RequireAuth), services)
		}
		if services.Auth != nil {
			applications := handler.OwnerApplications{Service: services.Auth}
			requireAuth := middlewares.Auth.RequireAuth
			router.GET("/api/v1/account/owner-application", applications.Status, requireAuth)
			router.POST("/api/v1/account/owner-application", applications.Apply, requireAuth)
			router.GET("/api/v1/admin/owner-applications", applications.Pending, requireAuth)
			router.POST("/api/v1/admin/owner-applications/:id/review", applications.Review, requireAuth)
		}
		if services.Inventory != nil {
			operations := router.Group("/api/v1", middlewares.Auth.RequireAuth)
			inventory := handler.Inventory{Service: services.Inventory}
			operations.GET("/admin/movies/tmdb/:id", inventory.Preview)
			operations.POST("/admin/movies/import", inventory.Import)
			operations.GET("/admin/owners", inventory.ApprovedOwners)
			operations.POST("/admin/cinemas", inventory.CreateCinema)
			operations.GET("/owner/cinemas", inventory.OwnerCinemas)
			operations.POST("/owner/cinemas/:id/screens", inventory.CreateScreen)
			operations.POST("/owner/screens/:id/layouts", inventory.PublishLayout)
			operations.POST("/owner/screens/:id/shows", inventory.Schedule)
		}
	}
	discovery := handler.Discovery{Server: s}
	public := router.Group("/api/v1")
	public.GET("/movies", discovery.Movies)
	public.GET("/cinemas", discovery.Cinemas)
	public.GET("/shows", discovery.Shows)
	public.GET("/shows/:id/seats", discovery.Seats)

	return router
}

func registerCommerceRoutes(group *echo.Group, services *service.Services) {
	payments := handler.Payments{Payments: services.Payments, Reservations: services.Reservations}
	admission := handler.Admission{Service: services.Admission}
	group.POST("/reservations", payments.Reserve)
	group.GET("/reservations", payments.ActiveHold)
	group.POST("/reservations/:id/payments", payments.Start)
	group.GET("/reservations/:id/status", payments.Status)
	group.GET("/bookings", admission.Bookings)
	group.GET("/bookings/upcoming", admission.Upcoming)
	group.GET("/bookings/:id/ticket", admission.Ticket)
	group.POST("/bookings/:id/cancel", admission.CancelBooking)
	group.POST("/tickets/redeem", admission.Redeem)
	group.POST("/shows/:id/cancel", admission.CancelShow)
	group.GET("/shows/:id/cancellation-status", admission.CancellationStatus)
}
