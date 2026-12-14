package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
)

// App инкапсулирует оба сервера для удобного управления и тестирования
type App struct {
	fiberApp   *fiber.App
	grpcServer *grpc.Server
	httpAddr   string
	grpcAddr   string
	grpcLis    net.Listener
}

func NewApp(httpAddr, grpcAddr string) *App {
	// 1. Настройка Fiber
	fApp := fiber.New(fiber.Config{})

	fApp.Get("/ping", func(c fiber.Ctx) error {
		return c.SendString("pong")
	})

	// Эндпоинт для имитации долгого запроса (нужен для теста)
	fApp.Get("/slow", func(c fiber.Ctx) error {
		time.Sleep(500 * time.Millisecond)
		return c.SendString("done")
	})

	// 2. Настройка gRPC
	gServer := grpc.NewServer()
	healthServer := health.NewServer()
	healthServer.SetServingStatus("", grpc_health_v1.HealthCheckResponse_SERVING)
	grpc_health_v1.RegisterHealthServer(gServer, healthServer)

	return &App{
		fiberApp:   fApp,
		grpcServer: gServer,
		httpAddr:   httpAddr,
		grpcAddr:   grpcAddr,
	}
}

// Run запускает серверы и блокируется до отмены контекста
func (a *App) Run(ctx context.Context) error {
	var err error
	a.grpcLis, err = net.Listen("tcp", a.grpcAddr)
	if err != nil {
		return fmt.Errorf("failed to listen grpc: %w", err)
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 2)

	// Запуск HTTP (Fiber)
	wg.Add(1)
	go func() {
		defer wg.Done()
		log.Printf("Starting HTTP server on %s", a.httpAddr)
		if err := a.fiberApp.Listen(a.httpAddr, fiber.ListenConfig{
			DisableStartupMessage: true,
		}); err != nil {
			errCh <- fmt.Errorf("fiber error: %w", err)
		}
	}()

	// Запуск gRPC
	wg.Add(1)
	go func() {
		defer wg.Done()
		log.Printf("Starting gRPC server on %s", a.grpcLis.Addr().String())
		if err := a.grpcServer.Serve(a.grpcLis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			errCh <- fmt.Errorf("grpc error: %w", err)
		}
	}()

	// Ожидание сигнала завершения или критической ошибки при старте
	select {
	case <-ctx.Done():
		log.Println("Shutdown signal received...")
	case err := <-errCh:
		return err
	}

	// --- Процесс Graceful Shutdown ---
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var shutdownWg sync.WaitGroup

	// Остановка Fiber
	shutdownWg.Add(1)
	go func() {
		defer shutdownWg.Done()
		log.Println("Shutting down HTTP server...")
		if err := a.fiberApp.ShutdownWithContext(shutdownCtx); err != nil {
			log.Printf("HTTP shutdown error: %v", err)
		}
		log.Println("HTTP server stopped")
	}()

	// Остановка gRPC
	shutdownWg.Add(1)
	go func() {
		defer shutdownWg.Done()
		log.Println("Shutting down gRPC server...")

		stopped := make(chan struct{})
		go func() {
			a.grpcServer.GracefulStop()
			close(stopped)
		}()

		select {
		case <-stopped:
			log.Println("gRPC server stopped gracefully")
		case <-shutdownCtx.Done():
			log.Println("gRPC shutdown timeout, forcing stop...")
			a.grpcServer.Stop()
		}
	}()

	shutdownWg.Wait()
	wg.Wait()
	log.Println("Application exited cleanly")
	return nil
}

func main() {
	if _, err := LoadConfig(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	fmt.Println("STASRTED")
	// Слушаем SIGINT (Ctrl+C) и SIGTERM (Docker/K8s)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	app := NewApp(":8080", ":9090")
	if err := app.Run(ctx); err != nil {
		log.Fatalf("Application failed: %v", err)
	}
}
