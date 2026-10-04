// Package metrics exposes the server's metrics through the OpenTelemetry SDK
// with a Prometheus exporter. They are served only on HEARTHKEY_METRICS_ADDR,
// never on the API port, and no label ever carries a key name or an actor
// id: request duration is by route template, method and status; the pool
// gauges are connection counts; identities and tokens are totals. An OTLP
// exporter to a collector is a configuration change on the same SDK.
package metrics

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel/attribute"
	otelprom "go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// Counter is what the gauges read on every scrape; the store implements it.
// Every count is a total: no label carries a project, an environment or a
// name.
type Counter interface {
	CountIdentities(ctx context.Context) (int, error)
	CountLiveTokens(ctx context.Context, now time.Time) (map[model.PrincipalType]int, error)
	CountProjects(ctx context.Context) (int, error)
	CountEnvironments(ctx context.Context) (int, error)
	CountFolders(ctx context.Context) (int, error)
	CountGroups(ctx context.Context) (int, error)
	CountCustomRoles(ctx context.Context) (int, error)
	CountOrganizations(ctx context.Context) (int, error)
	// CountUsersByStatus is the one count with a label, and the label is the
	// state a row is in (invited, active, disabled), never a person.
	CountUsersByStatus(ctx context.Context) (map[model.UserStatus]int, error)
}

// Metrics owns the meter provider and the registry the handler serves.
type Metrics struct {
	provider     *sdkmetric.MeterProvider
	registry     *prometheus.Registry
	duration     metric.Float64Histogram
	mailAttempts metric.Int64Counter
	photoUploads metric.Int64Counter
	mfaAttempts  metric.Int64Counter
	invitations  metric.Int64Counter
	resetLinks   metric.Int64Counter
	decisions    metric.Int64Counter
	resolution   metric.Float64Histogram
	checkIns     metric.Int64Counter
	// leaseValidUntil is the stored lease's validUntil in Unix seconds, zero
	// with no lease; the licence client sets it and a scrape reads it.
	leaseValidUntil atomic.Int64
	log             *slog.Logger
}

// scrapeTimeout bounds the count queries a scrape triggers.
const scrapeTimeout = 5 * time.Second

// New builds the provider and registers every instrument. pool and counts
// may be nil, in which case their gauges are not registered.
func New(pool *pgxpool.Pool, counts Counter, log *slog.Logger) (*Metrics, error) {
	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	exporter, err := otelprom.New(otelprom.WithRegisterer(reg), otelprom.WithoutScopeInfo(), otelprom.WithoutTargetInfo())
	if err != nil {
		return nil, fmt.Errorf("metrics exporter: %w", err)
	}
	m := &Metrics{
		provider: sdkmetric.NewMeterProvider(sdkmetric.WithReader(exporter)),
		registry: reg,
		log:      log,
	}
	meter := m.provider.Meter("hearthkey")

	m.duration, err = meter.Float64Histogram("http.server.request.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Time to serve a request, by method, route template and status."),
		metric.WithExplicitBucketBoundaries(0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10))
	if err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}

	m.mailAttempts, err = meter.Int64Counter("hearthkey.mail.attempts",
		metric.WithDescription("mail.Mailer send attempts, by template and outcome (sent, failed, not_configured)."))
	if err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}

	m.photoUploads, err = meter.Int64Counter("hearthkey.photo.uploads",
		metric.WithDescription("Profile photo uploads, by outcome: stored, or the code that refused them."))
	if err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}

	m.mfaAttempts, err = meter.Int64Counter("hearthkey.mfa.attempts",
		metric.WithDescription("Second-step sign-in attempts, by method and outcome: accepted, or the code that refused them."))
	if err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}

	m.invitations, err = meter.Int64Counter("hearthkey.invitations",
		metric.WithDescription("Invitation links, by outcome: issued, resent, accepted, or refused because the link would not resolve."))
	if err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}

	m.resetLinks, err = meter.Int64Counter("hearthkey.reset_links",
		metric.WithDescription("Password reset links, by outcome: issued, used, or refused because the link would not resolve."))
	if err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}

	m.decisions, err = meter.Int64Counter("hearthkey.permission.decisions",
		metric.WithDescription("Permission decisions, by subject, action and outcome (allowed, denied)."))
	if err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}

	m.resolution, err = meter.Float64Histogram("hearthkey.permission.resolution.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Time to resolve one caller's rules in one project."),
		metric.WithExplicitBucketBoundaries(0.0005, 0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 1))
	if err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}

	m.checkIns, err = meter.Int64Counter("hearthkey.license.check_ins",
		metric.WithDescription("Licence check-ins, by outcome: ok, invalid, bound_elsewhere, revoked, unreachable, lease_refused."))
	if err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}
	validUntil, err := meter.Int64ObservableGauge("hearthkey.license.lease.valid_until",
		metric.WithUnit("s"),
		metric.WithDescription("When the stored licence lease stops being valid, in Unix seconds; zero with no lease."))
	if err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}
	if _, err = meter.RegisterCallback(func(_ context.Context, o metric.Observer) error {
		o.ObserveInt64(validUntil, m.leaseValidUntil.Load())
		return nil
	}, validUntil); err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}

	if pool != nil {
		if err := registerPool(meter, pool); err != nil {
			return nil, fmt.Errorf("metrics: %w", err)
		}
	}
	if counts != nil {
		if err := m.registerCounts(meter, counts); err != nil {
			return nil, fmt.Errorf("metrics: %w", err)
		}
	}
	return m, nil
}

func registerPool(meter metric.Meter, pool *pgxpool.Pool) error {
	conns, err := meter.Int64ObservableGauge("hearthkey.db.pool.connections", metric.WithDescription("Connections in the pool by state."))
	if err != nil {
		return err
	}
	maxConns, err := meter.Int64ObservableGauge("hearthkey.db.pool.max_connections", metric.WithDescription("Pool size limit."))
	if err != nil {
		return err
	}
	acquires, err := meter.Int64ObservableCounter("hearthkey.db.pool.acquires", metric.WithDescription("Connections handed out since start."))
	if err != nil {
		return err
	}
	emptyAcquires, err := meter.Int64ObservableCounter("hearthkey.db.pool.empty_acquires", metric.WithDescription("Acquires that had to wait for a connection."))
	if err != nil {
		return err
	}
	wait, err := meter.Float64ObservableCounter("hearthkey.db.pool.acquire_wait", metric.WithUnit("s"), metric.WithDescription("Total time spent waiting to acquire a connection."))
	if err != nil {
		return err
	}
	_, err = meter.RegisterCallback(func(_ context.Context, o metric.Observer) error {
		st := pool.Stat()
		o.ObserveInt64(conns, int64(st.IdleConns()), metric.WithAttributes(attribute.String("state", "idle")))
		o.ObserveInt64(conns, int64(st.AcquiredConns()), metric.WithAttributes(attribute.String("state", "acquired")))
		o.ObserveInt64(conns, int64(st.ConstructingConns()), metric.WithAttributes(attribute.String("state", "constructing")))
		o.ObserveInt64(maxConns, int64(st.MaxConns()))
		o.ObserveInt64(acquires, st.AcquireCount())
		o.ObserveInt64(emptyAcquires, st.EmptyAcquireCount())
		o.ObserveFloat64(wait, st.AcquireDuration().Seconds())
		return nil
	}, conns, maxConns, acquires, emptyAcquires, wait)
	return err
}

func (m *Metrics) registerCounts(meter metric.Meter, counts Counter) error {
	identities, err := meter.Int64ObservableGauge("hearthkey.identities", metric.WithDescription("Machine identities."))
	if err != nil {
		return err
	}
	tokens, err := meter.Int64ObservableGauge("hearthkey.tokens", metric.WithDescription("Live access tokens by principal type: user sessions and identity tokens."))
	if err != nil {
		return err
	}
	projects, err := meter.Int64ObservableGauge("hearthkey.projects", metric.WithDescription("Projects that are not deleted."))
	if err != nil {
		return err
	}
	environments, err := meter.Int64ObservableGauge("hearthkey.environments", metric.WithDescription("Environments that are not deleted, across every live project."))
	if err != nil {
		return err
	}
	folders, err := meter.Int64ObservableGauge("hearthkey.folders", metric.WithDescription("Folders that are not deleted, across every live project; the root of each is one of them."))
	if err != nil {
		return err
	}
	groups, err := meter.Int64ObservableGauge("hearthkey.groups", metric.WithDescription("Groups: named sets of users and identities that join projects as one."))
	if err != nil {
		return err
	}
	customRoles, err := meter.Int64ObservableGauge("hearthkey.custom_roles", metric.WithDescription("Roles projects wrote themselves, across every live project; the built-in ones are code and are not counted."))
	if err != nil {
		return err
	}
	organizations, err := meter.Int64ObservableGauge("hearthkey.organizations.total", metric.WithDescription("Organizations that are not deleted."))
	if err != nil {
		return err
	}
	users, err := meter.Int64ObservableGauge("hearthkey.users", metric.WithDescription("People on this instance by status: invited, active, disabled."))
	if err != nil {
		return err
	}
	_, err = meter.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		ctx, cancel := context.WithTimeout(ctx, scrapeTimeout)
		defer cancel()
		n, err := counts.CountIdentities(ctx)
		if err != nil {
			m.log.Warn("metrics: count identities", "err", err)
			return nil // a failed scrape of one gauge must not fail the rest
		}
		o.ObserveInt64(identities, int64(n))
		live, err := counts.CountLiveTokens(ctx, time.Now())
		if err != nil {
			m.log.Warn("metrics: count tokens", "err", err)
			return nil
		}
		for typ, n := range live {
			o.ObserveInt64(tokens, int64(n), metric.WithAttributes(attribute.String("principal_type", string(typ))))
		}
		if n, err = counts.CountProjects(ctx); err != nil {
			m.log.Warn("metrics: count projects", "err", err)
			return nil
		}
		o.ObserveInt64(projects, int64(n))
		if n, err = counts.CountEnvironments(ctx); err != nil {
			m.log.Warn("metrics: count environments", "err", err)
			return nil
		}
		o.ObserveInt64(environments, int64(n))
		if n, err = counts.CountFolders(ctx); err != nil {
			m.log.Warn("metrics: count folders", "err", err)
			return nil
		}
		o.ObserveInt64(folders, int64(n))
		if n, err = counts.CountGroups(ctx); err != nil {
			m.log.Warn("metrics: count groups", "err", err)
			return nil
		}
		o.ObserveInt64(groups, int64(n))
		if n, err = counts.CountCustomRoles(ctx); err != nil {
			m.log.Warn("metrics: count custom roles", "err", err)
			return nil
		}
		o.ObserveInt64(customRoles, int64(n))
		if n, err = counts.CountOrganizations(ctx); err != nil {
			m.log.Warn("metrics: count organizations", "err", err)
			return nil
		}
		o.ObserveInt64(organizations, int64(n))
		byStatus, err := counts.CountUsersByStatus(ctx)
		if err != nil {
			m.log.Warn("metrics: count users", "err", err)
			return nil
		}
		for status, n := range byStatus {
			o.ObserveInt64(users, int64(n), metric.WithAttributes(attribute.String("status", string(status))))
		}
		return nil
	}, identities, tokens, projects, environments, folders, groups, customRoles, organizations, users)
	return err
}

// Handler serves the Prometheus text format.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

// Middleware records the duration of every request under its chi route
// template, so a request for /api/v1/secrets/jellyfin/DB_PASSWORD is
// counted as /api/v1/secrets/*. Requests that matched no route carry no
// route label. The method label is bounded to the standard methods.
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		start := time.Now()
		next.ServeHTTP(ww, r)
		attrs := []attribute.KeyValue{
			attribute.String("http.request.method", boundedMethod(r.Method)),
			attribute.Int("http.response.status_code", ww.Status()),
		}
		if rctx := chi.RouteContext(r.Context()); rctx != nil {
			if route := rctx.RoutePattern(); route != "" {
				attrs = append(attrs, attribute.String("http.route", route))
			}
		}
		m.duration.Record(r.Context(), time.Since(start).Seconds(), metric.WithAttributes(attrs...))
	})
}

// RecordMailAttempt implements mail.MetricsRecorder: it counts one
// mail.Mailer send attempt by template and outcome (sent, failed,
// not_configured), both fixed enumerations; never a recipient or an
// address.
func (m *Metrics) RecordMailAttempt(template, outcome string) {
	m.mailAttempts.Add(context.Background(), 1, metric.WithAttributes(
		attribute.String("template", template),
		attribute.String("outcome", outcome),
	))
}

// RecordPhotoUpload implements server.PhotoMetrics: it counts one profile
// photo upload by outcome, which is "stored" or the code that refused it,
// both fixed enumerations; never a person.
func (m *Metrics) RecordPhotoUpload(outcome string) {
	m.photoUploads.Add(context.Background(), 1, metric.WithAttributes(attribute.String("outcome", outcome)))
}

// RecordMFAAttempt implements server.MFAMetrics: it counts one second-step
// sign-in attempt by method ("otp", "recovery", "passkey") and outcome ("accepted" or
// the code that refused it), both fixed enumerations; never a person.
func (m *Metrics) RecordMFAAttempt(method, outcome string) {
	m.mfaAttempts.Add(context.Background(), 1, metric.WithAttributes(
		attribute.String("method", method),
		attribute.String("outcome", outcome),
	))
}

// RecordInvitation implements server.LinkMetrics: it counts one thing that
// happened to an invitation link by outcome, a fixed enumeration; never a
// person, an address or a token.
func (m *Metrics) RecordInvitation(outcome string) {
	m.invitations.Add(context.Background(), 1, metric.WithAttributes(attribute.String("outcome", outcome)))
}

// RecordResetLink implements server.LinkMetrics: it counts one thing that
// happened to a password reset link by outcome, on the same terms.
func (m *Metrics) RecordResetLink(outcome string) {
	m.resetLinks.Add(context.Background(), 1, metric.WithAttributes(attribute.String("outcome", outcome)))
}

// RecordPermissionDecision implements server.PermissionMetrics: it counts one
// permission decision by subject, action and outcome, all three fixed
// enumerations from internal/authz's table; never a project, a role or a
// person.
func (m *Metrics) RecordPermissionDecision(subject, action, outcome string) {
	m.decisions.Add(context.Background(), 1, metric.WithAttributes(
		attribute.String("subject", subject),
		attribute.String("action", action),
		attribute.String("outcome", outcome),
	))
}

// RecordPermissionResolution implements server.PermissionMetrics: it times one
// resolution of a caller's rules in a project. Its one label says whether the
// project had an organization, whose door is asked beside the resolution;
// never which one, because the interesting question is the shape of the
// distribution.
func (m *Metrics) RecordPermissionResolution(seconds float64, organization bool) {
	m.resolution.Record(context.Background(), seconds, metric.WithAttributes(attribute.Bool("organization", organization)))
}

// RecordLicenseCheckIn counts one licence check-in by outcome, a fixed
// enumeration; never a key, a licence id or an instance id.
func (m *Metrics) RecordLicenseCheckIn(outcome string) {
	m.checkIns.Add(context.Background(), 1, metric.WithAttributes(attribute.String("outcome", outcome)))
}

// SetLicenseLeaseValidUntil records when the stored lease stops being valid;
// the zero time is no lease.
func (m *Metrics) SetLicenseLeaseValidUntil(t time.Time) {
	if t.IsZero() {
		m.leaseValidUntil.Store(0)
		return
	}
	m.leaseValidUntil.Store(t.Unix())
}

// Shutdown flushes and stops the provider.
func (m *Metrics) Shutdown(ctx context.Context) error {
	return m.provider.Shutdown(ctx)
}

func boundedMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return method
	}
	return "_OTHER"
}
