// Monolith entry point — combines auth-service, core-api, and ai-service into a
// single binary. Used for single-host deployments (Render free tier, etc.) while
// keeping the codebase organised as microservices for easy future splitting.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"lumintora/pkg/db"
	"lumintora/pkg/middleware"
	aih "lumintora/services/ai-service/handlers"
	authh "lumintora/services/auth-service/handlers"
	coreh "lumintora/services/core-api/handlers"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

func main() {
	database, err := db.Connect()
	if err != nil {
		log.Fatalf("database connection failed: %v", err)
	}
	defer database.Close()

	if err := db.Migrate(database); err != nil {
		log.Fatalf("migrations failed: %v", err)
	}
	log.Println("✅ database ready")

	// Handlers from all three services
	authHandler := authh.NewAuthHandler(database)
	googleHandler := authh.NewGoogleHandler(database)
	pathHandler := coreh.NewPathHandler(database)
	moduleHandler := coreh.NewModuleHandler(database)
	userHandler := coreh.NewUserHandler(database)
	waitlistHandler := coreh.NewWaitlistHandler(database)
	leaderboardHandler := coreh.NewLeaderboardHandler(database)
	feedbackHandler := coreh.NewFeedbackHandler(database)
	contactHandler := coreh.NewContactHandler(database)
	careersHandler := coreh.NewCareersHandler(database)
	certHandler := coreh.NewCertificateHandler(database)
	blogHandler := coreh.NewBlogHandler(database)
	hackathonHandler := coreh.NewHackathonHandler(database)
	sdHandler := coreh.NewSystemDesignHandler(database)
	hiringHandler := coreh.NewHiringHandler(database)
	debugHandler := coreh.NewDebugHandler(database)
	aiHandler := aih.NewAIHandler(database)
	chatHandler := aih.NewChatHandler(aiHandler)
	execHandler := aih.NewExecHandler()
	quizHandler := aih.NewQuizHandler(database)
	forgeHandler := aih.NewForgeHandler(database, aiHandler)

	r := chi.NewRouter()
	r.Use(chimiddleware.Logger)
	r.Use(chimiddleware.Recoverer)
	r.Use(chimiddleware.Compress(5))
	r.Use(chimiddleware.RequestID)
	r.Use(chimiddleware.RealIP)
	allowedOrigins := map[string]bool{
		"http://localhost:3000":    true,
		"http://localhost:5173":    true,
		"https://lumintora.in":     true,
		"https://www.lumintora.in": true,
	}
	// Also allow extra origins from CORS_ORIGINS env var (comma-separated).
	for _, o := range strings.Split(getEnv("CORS_ORIGINS", ""), ",") {
		if o = strings.TrimSpace(o); o != "" {
			allowedOrigins[o] = true
		}
	}
	r.Use(cors.Handler(cors.Options{
		AllowOriginFunc: func(r *http.Request, origin string) bool {
			if allowedOrigins[origin] {
				return true
			}
			// Allow all Cloudflare Pages preview deployments.
			return strings.HasSuffix(origin, ".lumintora-frontend.pages.dev") ||
				strings.HasSuffix(origin, ".pages.dev")
		},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-ID"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok","service":"lumintora-api"}`))
	})

	r.Route("/api/v1", func(r chi.Router) {
		// Public
		r.Post("/auth/register", authHandler.Register)
		r.Post("/auth/login", authHandler.Login)
		r.Post("/auth/forgot-password", authHandler.ForgotPassword)
		r.Post("/auth/reset-password", authHandler.ResetPassword)
		r.Get("/auth/google", googleHandler.Redirect)
		r.Get("/auth/google/callback", googleHandler.Callback)
		r.Post("/auth/google/complete", googleHandler.Complete)
		r.Post("/waitlist", waitlistHandler.Join)
		r.Post("/contact", contactHandler.Submit)
		r.Post("/chat", chatHandler.Chat)
		r.Post("/careers/apply", careersHandler.Apply)
		r.Get("/leaderboard", leaderboardHandler.Get)
		r.Get("/certificates/verify", certHandler.Verify)

		// Community blog (public reads)
		r.Get("/blog", blogHandler.List)
		r.Get("/blog/{slug}", blogHandler.Get)

		// Hackathons (public reads)
		r.Get("/hackathons", hackathonHandler.List)
		r.Get("/hackathons/{slug}", hackathonHandler.Get)

		// System Design Lab (public — the page works signed-in or out)
		r.Get("/system-design/challenge", sdHandler.Challenge)
		r.Post("/system-design/evaluate", sdHandler.Evaluate)

		// Hiring Loop (public)
		r.Get("/hiring/loop", hiringHandler.Loop)
		r.Post("/hiring/score", hiringHandler.Score)
		r.Post("/hiring/decide", hiringHandler.Decide)

		// AI Debugging (public)
		r.Get("/debug/challenge", debugHandler.Challenge)
		r.Post("/debug/hint", debugHandler.Hint)

		// Protected
		r.Group(func(r chi.Router) {
			r.Use(middleware.JWTAuth)

			r.Post("/feedback", feedbackHandler.Submit)

			// Community blog (authoring)
			r.Post("/blog", blogHandler.Create)
			r.Get("/me/blog", blogHandler.Mine)
			r.Patch("/blog/{slug}", blogHandler.Update)
			r.Delete("/blog/{slug}", blogHandler.Delete)

			// Hackathons (hosting)
			r.Post("/hackathons", hackathonHandler.Create)
			r.Get("/me/hackathons", hackathonHandler.Mine)
			r.Patch("/hackathons/{slug}", hackathonHandler.Update)
			r.Delete("/hackathons/{slug}", hackathonHandler.Delete)

			// Hackathons (participation)
			r.Get("/me/registrations", hackathonHandler.MyRegistrations)
			r.Get("/hackathons/{slug}/registration", hackathonHandler.MyRegistration)
			r.Post("/hackathons/{slug}/register", hackathonHandler.Register)
			r.Delete("/hackathons/{slug}/register", hackathonHandler.Unregister)
			r.Get("/hackathons/{slug}/registrations", hackathonHandler.Registrations)

			// User
			r.Get("/me", userHandler.Me)
			r.Patch("/me", userHandler.Update)
			r.Get("/me/activity", userHandler.Activity)

			// Paths
			r.Get("/paths", pathHandler.List)
			r.Post("/paths", pathHandler.Create)
			r.Get("/paths/{pathID}", pathHandler.Get)
			r.Delete("/paths/{pathID}", pathHandler.Delete)
			r.Post("/paths/{pathID}/adapt", aiHandler.Adapt)

			// Modules
			r.Get("/paths/{pathID}/modules", moduleHandler.List)
			r.Get("/modules/{moduleID}", moduleHandler.Get)
			r.Get("/modules/{moduleID}/content", aiHandler.GetContent)
			r.Post("/modules/{moduleID}/start", moduleHandler.Start)
			r.Post("/modules/{moduleID}/complete", moduleHandler.Complete)
			r.Post("/modules/{moduleID}/feedback", moduleHandler.Feedback)
			r.Get("/modules/{moduleID}/quiz", aiHandler.GetQuiz)
			r.Post("/modules/{moduleID}/quiz", quizHandler.SubmitQuiz)

			// AI
			r.Post("/ai/generate-path", aiHandler.GeneratePath)
			r.Post("/ai/explain", aiHandler.Explain)
			r.Post("/ai/hint", aiHandler.Hint)
			r.Post("/ai/evaluate-code", aiHandler.EvaluateCode)
			r.Post("/ai/debug", aiHandler.DebugCode)
			r.Post("/ai/generate-resume", aiHandler.GenerateResume)

			// Certificates
			r.Post("/certificates", certHandler.Issue)

			// Code execution
			r.Post("/execute", execHandler.Execute)

			// Forge — adaptive technical refresh
			r.Get("/forge/skills", forgeHandler.Skills)
			r.Get("/forge/skills/{topicKey}", forgeHandler.SkillDetail)
			r.Post("/forge/refresh/start", forgeHandler.StartRefresh)
			r.Post("/forge/refresh/{sessionID}/diagnostic", forgeHandler.SubmitDiagnostic)
			r.Post("/forge/refresh/{sessionID}/next", forgeHandler.NextActivity)
			r.Post("/forge/refresh/{sessionID}/complete", forgeHandler.CompleteRefresh)
			r.Post("/forge/activities/{activityID}/answer", forgeHandler.AnswerActivity)
			r.Post("/forge/tutor", forgeHandler.Tutor)
			r.Post("/forge/interview/start", forgeHandler.InterviewStart)
			r.Post("/forge/interview/{interviewID}/reply", forgeHandler.InterviewReply)
			r.Post("/forge/interview/{interviewID}/finish", forgeHandler.InterviewFinish)
		})
	})

	port := getEnv("PORT", "8080")
	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      r,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 180 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		log.Printf("🚀 lumintora-api running on port %s", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()
	<-quit
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
