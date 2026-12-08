package keycloakhelper

import (
	"context"
	"fmt"
	"time"

	"github.com/thomasbuchinger/homelab-api/pkg/kubernetes"
	"go.uber.org/zap"
)

const pollInterval = 10 * time.Minute

type SecretRef struct {
	Namespace string
	Name      string
	Key       string
}

type DeploymentRef struct {
	Namespace string
	Name      string
}

type AppConfig struct {
	Name    string
	Source  SecretRef
	Target  SecretRef
	Path    string
	Restart DeploymentRef
}

// apps is the hardcoded registry of managed apps. To manage a further app,
// add a single entry here — no new binary, deployment or RBAC review is
// needed beyond extending the helper's ClusterRole resource names.
var apps = []AppConfig{
	{
		Name:   "matrix",
		Source: SecretRef{Namespace: "keycloak", Name: "keycloak-client-secret-client-matrix", Key: "CLIENT_SECRET"},
		Target: SecretRef{Namespace: "matrix", Name: "matrix-matrix-authentication-service", Key: "user-keycloak"},
		// Matrix has exactly one OIDC provider, so the first element is
		// addressed by index (see .agents/CONTEXT.md).
		Path:    "$.upstream_oauth2.providers[0].client_secret",
		Restart: DeploymentRef{Namespace: "matrix", Name: "matrix-matrix-authentication-service"},
	},
	// Remove immich, because we might not need it, if we switch to helm chart
	// {
	// 	Name:    "immich",
	// 	Source:  SecretRef{Namespace: "keycloak", Name: "keycloak-client-secret-client-immich", Key: "CLIENT_SECRET"},
	// 	Target:  SecretRef{Namespace: "immich", Name: "immich-app-config", Key: "immich-config.yaml"},
	// 	Path:    "$.oauth.clientSecret",
	// 	Restart: DeploymentRef{Namespace: "immich", Name: "immich-server"},
	// },
}

func SyncLoop(ctx context.Context, logger *zap.SugaredLogger) {
	k8s, err := kubernetes.NewKubernetesClient()
	if err != nil {
		panic(fmt.Errorf("creating Kubernetes client: %w", err))
	}
	for {
		for _, app := range apps {
			SyncApp(ctx, k8s, app, logger)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pollInterval):
		}
	}
}
func SyncApp(ctx context.Context, k8s *kubernetes.KubernetesClient, app AppConfig, logger *zap.SugaredLogger) {
	if err := ctx.Err(); err != nil {
		return
	}

	sourceSecret, err := k8s.GetSecret(app.Source.Namespace, app.Source.Name)
	if err != nil {
		panic(fmt.Errorf("app %s: reading source secret %s/%s: %w", app.Name, app.Source.Namespace, app.Source.Name, err))
	}
	targetSecret, err := k8s.GetSecret(app.Target.Namespace, app.Target.Name)
	if err != nil {
		panic(fmt.Errorf("app %s: reading target secret %s/%s: %w", app.Name, app.Target.Namespace, app.Target.Name, err))
	}

	updatedConfig, changed, err := SetSecretAtPath(
		string(targetSecret.Data[app.Target.Key]), app.Path, string(sourceSecret.Data[app.Source.Key]))
	if err != nil {
		panic(fmt.Errorf("app %s: ensuring client secret at %s (source %s/%s, target %s/%s): %w",
			app.Name, app.Path, app.Source.Namespace, app.Source.Name, app.Target.Namespace, app.Target.Name, err))
	}

	// The check timestamp advances on every successful sync, even when
	// nothing changed, so "fresh" is distinguishable from "no recent
	// changes".
	metricCheckTimestamp.WithLabelValues(app.Name).SetToCurrentTime()
	if !changed {
		logger.Infof("OK: %s client secret in sync, no action needed", app.Name)
		return
	}

	// Apply the field-level patch to the configuration secret...
	targetSecret.Data[app.Target.Key] = []byte(updatedConfig)
	if err := k8s.UpdateSecret(app.Target.Namespace, targetSecret); err != nil {
		panic(fmt.Errorf("app %s: updating target secret %s/%s: %w", app.Name, app.Target.Namespace, app.Target.Name, err))
	}
	metricChangeTotal.WithLabelValues(app.Name).Inc()
	metricChangeTimestamp.WithLabelValues(app.Name).SetToCurrentTime()

	// ...and restart the deployment so it picks up the new secret.
	if err := k8s.RestartDeployment(app.Restart.Namespace, app.Restart.Name); err != nil {
		panic(fmt.Errorf("app %s: restarting deployment %s/%s: %w", app.Name, app.Restart.Namespace, app.Restart.Name, err))
	}
	metricRestartTotal.WithLabelValues(app.Name).Inc()
	metricRestartTimestamp.WithLabelValues(app.Name).SetToCurrentTime()
	logger.Infof("OK: applied new client secret to %s/%s and requested restart of %s/%s",
		app.Target.Namespace, app.Target.Name, app.Restart.Namespace, app.Restart.Name)
}
