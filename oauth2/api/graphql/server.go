package graphql

import (
    "context"
    "net/http"
    "time"

    "github.com/99designs/gqlgen/graphql"
    "github.com/99designs/gqlgen/graphql/handler"
    "github.com/99designs/gqlgen/graphql/handler/extension"
    "github.com/99designs/gqlgen/graphql/handler/lru"
    "github.com/99designs/gqlgen/graphql/handler/transport"
    "github.com/99designs/gqlgen/graphql/playground"
    "github.com/gorilla/mux"
    "github.com/company/oauth2-module/oauth2/storage"
    "github.com/company/oauth2-module/oauth2/middleware/auth"
    "github.com/company/oauth2-module/oauth2/middleware/ratelimit"
)

// Server represents the GraphQL server
type Server struct {
    router *mux.Router
    store  storage.Storage
}

// NewServer creates a new GraphQL server
func NewServer(store storage.Storage) *Server {
    return &Server{
        router: mux.NewRouter(),
        store:  store,
    }
}

// Setup initializes the GraphQL server
func (s *Server) Setup() {
    // Create GraphQL handler
    srv := handler.New(NewExecutableSchema(Config{
        Resolvers: NewResolver(s.store),
    }))

    // Configure server features
    srv.AddTransport(transport.Options{})
    srv.AddTransport(transport.GET{})
    srv.AddTransport(transport.POST{})
    srv.AddTransport(transport.MultipartForm{})

    srv.SetQueryCache(lru.New(1000))

    srv.Use(extension.Introspection{})
    srv.Use(extension.AutomaticPersistedQuery{
        Cache: lru.New(100),
    })

    // Add complexity limit
    srv.Use(extension.FixedComplexityLimit(200))

    // Setup routes
    s.router.Handle("/graphql",
        chainMiddleware(
            srv,
            auth.Middleware(),
            ratelimit.Middleware(),
            timeoutMiddleware(30*time.Second),
            recoveryMiddleware(),
            loggingMiddleware(),
        ),
    ).Methods("POST", "GET")

    // Setup playground
    s.router.Handle("/playground",
        playground.Handler("OAuth2 GraphQL API", "/graphql"),
    ).Methods("GET")
}

// ServeHTTP implements http.Handler
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    s.router.ServeHTTP(w, r)
}

// Middleware helpers
func chainMiddleware(handler http.Handler, middleware ...func(http.Handler) http.Handler) http.Handler {
    for i := len(middleware) - 1; i >= 0; i-- {
        handler = middleware[i](handler)
    }
    return handler
}

func timeoutMiddleware(timeout time.Duration) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            ctx, cancel := context.WithTimeout(r.Context(), timeout)
            defer cancel()

            r = r.WithContext(ctx)
            next.ServeHTTP(w, r)
        })
    }
}

func recoveryMiddleware() func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            defer func() {
                if err := recover(); err != nil {
                    w.WriteHeader(http.StatusInternalServerError)
                    resp := graphql.Response{
                        Errors: []*graphql.Error{
                            {
                                Message: "Internal server error",
                                Extensions: map[string]interface{}{
                                    "code": "INTERNAL_ERROR",
                                },
                            },
                        },
                    }
                    w.Write(resp.ToJSON())
                }
            }()
            next.ServeHTTP(w, r)
        })
    }
}

func loggingMiddleware() func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            start := time.Now()

            // Create a custom response writer to capture status code
            rw := &responseWriter{ResponseWriter: w}
            next.ServeHTTP(rw, r)

            // Log request details
            duration := time.Since(start)
            logger.Info("GraphQL request",
                "method", r.Method,
                "path", r.URL.Path,
                "status", rw.status,
                "duration", duration,
                "ip", r.RemoteAddr,
            )
        })
    }
}

// Custom response writer to capture status code
type responseWriter struct {
    http.ResponseWriter
    status int
}

func (rw *responseWriter) WriteHeader(code int) {
    rw.status = code
    rw.ResponseWriter.WriteHeader(code)
}

// Logger interface
type Logger interface {
    Info(msg string, keyvals ...interface{})
}

var logger Logger = &defaultLogger{}

// SetLogger sets the logger for the GraphQL server
func SetLogger(l Logger) {
    logger = l
}

// Default logger implementation
type defaultLogger struct{}

func (l *defaultLogger) Info(msg string, keyvals ...interface{}) {
    // Default to standard logging
    // In production, this should be replaced with a proper logger
}