package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v3"
)

func main() {
	app := fiber.New()

	app.Get("/health", func(c fiber.Ctx) error {
		return c.SendString("OK")
	})

	// Запускаем сервер в отдельной горутине, чтобы не блокировать ожидание сигнала
	go func() {
		if err := app.Listen(":3000"); err != nil {
			log.Printf("Ошибка сервера: %v", err)
		}
	}()

	// Ждём сигнал прерывания (Ctrl+C в терминале или SIGTERM от Docker/Kubernetes)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Получен сигнал завершения, останавливаем сервер...")

	// Даём активным запросам до 5 секунд на завершение
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := app.ShutdownWithContext(ctx); err != nil {
		log.Fatalf("Принудительная остановка с ошибкой: %v", err)
	}

	// Здесь закрываем ресурсы: БД, очереди, кэш, сбрасываем метрики
	log.Println("Закрываем соединения и очищаем ресурсы...")

	log.Println("Сервер корректно остановлен")
}
