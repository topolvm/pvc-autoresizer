package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
	_ "k8s.io/client-go/plugin/pkg/client/auth"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	//+kubebuilder:scaffold:imports
)

var config struct {
	certDir                   string
	webhookAddr               string
	metricsAddr               string
	healthAddr                string
	namespaces                []string
	watchInterval             time.Duration
	prometheusURL             string
	prometheusLabelMatchers   string
	useK8sMetricsApi          bool
	k8sMetricsQPS             float32
	k8sMetricsBurst           int
	k8sMetricsRequestTimeout  time.Duration
	skipAnnotation            bool
	development               bool
	zapOpts                   zap.Options
	pvcMutatingWebhookEnabled bool
	metricsResetSizeThreshold uint64
}

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:   "pvc-autoresizer",
	Short: "PVC Autoresizer",
	Long: `pvc-autoresizer is an automatic volume resizer that edits PVCs if they have less than the specified ` +
		`amount of free filesystem capacity.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true
		return subMain()
	},
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

func init() {
	fs := rootCmd.Flags()
	fs.StringVar(&config.certDir, "cert-dir", "/certs", "webhook certificate directory")
	fs.StringVar(&config.webhookAddr, "webhook-addr", ":9443", "Listen address for the webhook endpoint")
	fs.StringVar(&config.metricsAddr, "metrics-addr", ":8080", "The address the metric endpoint binds to.")
	fs.StringVar(&config.healthAddr, "health-addr", ":8081", "The address of health/readiness probes.")
	fs.StringSliceVar(&config.namespaces, "namespaces", []string{},
		"Namespaces to resize PersistentVolumeClaims within. Empty for all namespaces.")
	fs.DurationVar(&config.watchInterval, "interval", 1*time.Minute, "Interval to monitor pvc capacity.")
	fs.StringVar(&config.prometheusURL, "prometheus-url", "", "Prometheus URL to query volume stats.")
	fs.StringVar(&config.prometheusLabelMatchers, "prometheus-label-matchers", "",
		"Comma-separated PromQL label matchers (e.g. cluster=\"prod\") added to the volume stats queries. "+
			"Use when the Prometheus endpoint aggregates metrics from multiple clusters.")
	fs.BoolVar(&config.useK8sMetricsApi, "use-k8s-metrics-api", false, "Use Kubernetes metrics API instead of Prometheus")
	fs.Float32Var(&config.k8sMetricsQPS, "k8s-metrics-qps", 0,
		"QPS of the Kubernetes client used with --use-k8s-metrics-api. "+
			"0 uses the client-go default (5) and a negative value disables rate limiting.")
	fs.IntVar(&config.k8sMetricsBurst, "k8s-metrics-burst", 0,
		"Burst of the Kubernetes client used with --use-k8s-metrics-api. 0 uses the client-go default (10). "+
			"Must be greater than 0 when --k8s-metrics-qps is greater than 0.")
	fs.DurationVar(&config.k8sMetricsRequestTimeout, "k8s-metrics-request-timeout", 10*time.Second,
		"Timeout of the metrics request to each node when --use-k8s-metrics-api is true.")
	fs.BoolVar(&config.skipAnnotation, "no-annotation-check", false, "Skip annotation check for StorageClass")
	fs.BoolVar(&config.development, "development", false, "Use development logger config")
	fs.BoolVar(&config.pvcMutatingWebhookEnabled, "pvc-mutating-webhook-enabled", true,
		"Enable the pvc mutating webhook endpoint")
	fs.Uint64Var(&config.metricsResetSizeThreshold, "metrics-reset-size-threshold", 0,
		"Reset metrics when their encoded size exceeds this threshold in bytes. Set 0 to disable. (default 0)")

	goflags := flag.NewFlagSet("zap", flag.ExitOnError)
	config.zapOpts.BindFlags(goflags)
	fs.AddGoFlagSet(goflags)
}
