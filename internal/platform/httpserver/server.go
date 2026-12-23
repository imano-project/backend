package httpserver

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	echoadapter "github.com/awslabs/aws-lambda-go-api-proxy/echo"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

func New() *echo.Echo {
	e := echo.New()
	e.HideBanner = true
	e.Use(middleware.Recover(), middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogStatus: true,

		LogError:    true,
		HandleError: true,
		LogValuesFunc: func(c echo.Context, v middleware.RequestLoggerValues) error {
			if v.Status >= http.StatusInternalServerError {
				c.Logger().Errorf("status=%d path=%s error=%v", v.Status, c.Request().URL.Path, v.Error)
				return nil
			}
			c.Logger().Infof("status=%d path=%s error=%v", v.Status, c.Request().URL.Path, v.Error)
			return nil
		},
	}))
	// Infrastructure liveness check.
	e.GET("/healthz", func(c echo.Context) error { return c.NoContent(http.StatusOK) })
	return e
}

// Run handles API Gateway REST API (payload v1) events in Lambda.
func Run(e *echo.Echo, address string) error {
	if os.Getenv("AWS_LAMBDA_RUNTIME_API") != "" {
		lambda.Start(echoadapter.New(e).ProxyWithContext)
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runHTTP(ctx, stop, e, address, 10*time.Second)
}

func runHTTP(ctx context.Context, stop context.CancelFunc, e *echo.Echo, address string, timeout time.Duration) error {
	// Serve がリスナーを登録してから Shutdown を許可する。
	ready := make(chan struct{})
	baseContext := e.Server.BaseContext
	e.Server.BaseContext = func(l net.Listener) context.Context {
		close(ready)
		if baseContext != nil {
			return baseContext(l)
		}
		return context.Background()
	}
	defer func() { e.Server.BaseContext = baseContext }()

	errCh := make(chan error, 1)
	go func() {
		err := e.Start(address)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		errCh <- err
	}()
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		stop() // 以降の SIGINT / SIGTERM は通常のシグナル処理に戻す。
	}

	select {
	case err := <-errCh:
		return err
	case <-ready:
	}
	shutdown, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	err := e.Shutdown(shutdown)
	if err != nil {
		err = errors.Join(err, e.Close())
	}
	return errors.Join(err, <-errCh)
}
