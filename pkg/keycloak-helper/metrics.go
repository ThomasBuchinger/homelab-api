package keycloakhelper

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	metricCheckTimestamp = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "keycloak_helper_clientsecret_check_timestamp",
		Help: "Unix timestamp of the last completed client secret check for the app",
	}, []string{"app"})
	metricChangeTimestamp = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "keycloak_helper_clientsecret_change_timestamp",
		Help: "Unix timestamp of the last applied client secret change for the app",
	}, []string{"app"})
	metricChangeTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "keycloak_helper_clientsecret_change_total",
		Help: "Total number of client secret changes applied for the app",
	}, []string{"app"})
	metricRestartTimestamp = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "keycloak_helper_clientsecret_restart_timestamp",
		Help: "Unix timestamp of the last deployment restart triggered by the client secret sync for the app",
	}, []string{"app"})
	metricRestartTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "keycloak_helper_clientsecret_restart_total",
		Help: "Total number of deployment restarts triggered by the client secret sync for the app",
	}, []string{"app"})
)
