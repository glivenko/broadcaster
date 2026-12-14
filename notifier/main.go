package main

import (
	"context"
	"fmt"
	"log"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v3"
)

// App инкапсулирует оба сервера для удобного управления и тестирования
type App struct {
	fiberApp *fiber.App
	httpAddr string
}

func NewApp(httpAddr string) *App {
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

	return &App{
		fiberApp: fApp,
		httpAddr: httpAddr,
	}
}

// Run запускает серверы и блокируется до отмены контекста
func (a *App) Run(ctx context.Context) error {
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

	shutdownWg.Wait()
	wg.Wait()
	log.Println("Application exited cleanly")
	return nil
}

func main() {
	// Слушаем SIGINT (Ctrl+C) и SIGTERM (Docker/K8s)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	app := NewApp(":8080")
	if err := app.Run(ctx); err != nil {
		log.Fatalf("Application failed: %v", err)
	}
}
