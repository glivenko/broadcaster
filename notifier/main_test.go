package main

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApp_GracefulShutdown(t *testing.T) {
	httpAddr := "127.0.0.1:18080"

	app := NewApp(httpAddr)
	ctx, cancel := context.WithCancel(context.Background())

	errCh := make(chan error, 1)
	go func() {
		errCh <- app.Run(ctx)
	}()

	// Ждём поднятия портов (в продакшене лучше использовать net.Listen("tcp", ":0") и передавать listener)
	require.Eventually(t, func() bool {
		resp, err := http.Get("http://" + httpAddr + "/ping")
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}, 2*time.Second, 50*time.Millisecond, "HTTP сервер не запустился вовремя")

	// 1. Проверяем HTTP (Fiber)
	resp, err := http.Get("http://" + httpAddr + "/ping")
	require.NoError(t, err)
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "pong", string(body))

	// 2. Инициируем Graceful Shutdown
	cancel()

	select {
	case runErr := <-errCh:
		require.NoError(t, runErr, "Приложение должно завершиться без ошибок")
	case <-time.After(3 * time.Second):
		t.Fatal("Таймаут ожидания graceful shutdown")
	}

	// 3. Убеждаемся, что порты закрыты и новые запросы отклоняются
	_, err = http.Get("http://" + httpAddr + "/ping")
	assert.Error(t, err, "HTTP сервер должен быть недоступен после остановки")
}
