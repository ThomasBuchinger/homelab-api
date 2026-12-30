package api

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/thomasbuchinger/homelab-api/pkg/common"
	"github.com/thomasbuchinger/homelab-api/pkg/reconciler"
)

var SyncthingDeviceIdMapping map[string]string = map[string]string{
	"JJIQV62-GSKZ5JB-7ORT5P2-K7OBLU6-2GCHWE5-3HNI4X7-2XVEBQD-P6D6JQT": "__skip__",
	"KA73NYG-7KJX5BO-TSWMNWC-J2WYBWV-B2WQK7X-G2B3TSX-M6EKEJS-BA2KLQQ": "BS13",
	"2C3RPBD-V4ZPEJW-5SDPWK6-H2FHE3Z-O4GF7AR-7QY7PDZ-3CXYXH6-OIV46Q6": "BUC Lenovo",
	"DWP4JSL-6SSJQW3-ZKG25PY-NWD7IZH-5OFOV2E-BVREQ63-BKMKOUO-44CKNAJ": "Nokia 3.4",
}
var SyncthingFolderStateMapping map[int]string = map[int]string{
	0: "Sync",
	1: "Sync",
	2: "Sync",
	3: "Progress",
	4: "Progress",
	5: "Progress",
	6: "Progress",
	7: "Progress",
	8: "Error",
}

func SetupBffApiEndpoints(r *gin.Engine) *gin.Engine {
	r.GET("/api/public/bff/paperless", handleComponentPaperless)
	r.GET("/api/public/bff/syncthing", handleComponentSyncthing)
	r.GET("/api/public/bff/kubernetes", handleComponentCombinedKubernetes)
	r.GET("/api/public/bff/nasv3", handleComponentNasv3)
	r.GET("/api/public/bff/jellyfin", handleComponentJellyfin)
	r.GET("/api/public/bff/smarthome", handleComponentSmarthome)
	r.GET("/api/public/bff/cve", handleComponentCve)

	if syncthingReatartable() {
		r.DELETE("/api/private/bff/syncthing/restart", handleCommandRestartSyncthing)
	}
	return r
}

func handleComponentPaperless(c *gin.Context) {
	m := reconciler.PaperlessMetrics

	c.JSON(http.StatusOK, gin.H{
		"status":          m.GetStatus(),
		"reason":          m.GetReason(),
		"total_documents": m.Metrics["docs_total"].Value,
		"new_documents":   m.Metrics["docs_new"].Value,
		"debug_tag_name":  fmt.Sprint(slices.Collect(maps.Keys(m.Metrics["tag_name"].GroupedValues))),
		"url":             "https://paperless.buc.sh",
		"alt_url":         "https://paperless.10.0.0.21.nip.io",
	})
}
func handleComponentNasv3(c *gin.Context) {
	node_exporter := reconciler.NasNodeMetrics
	backrest := reconciler.NasBackrestMetrics
	disks := []gin.H{}
	for disk, metric_value := range node_exporter.Metrics["btrfs_errors"].GroupedValues {
		cap_total, total_ok := node_exporter.Metrics["btrfs_total"].GroupedValues[disk]
		cap_free, free_ok := node_exporter.Metrics["btrfs_unused"].GroupedValues[disk]
		if strings.Contains(disk, "loop") && total_ok && free_ok {
			continue
		}

		disks = append(disks, gin.H{"display_name": disk, "btrfs_error": metric_value != 0, "capacity_free": cap_free, "capacity_total": cap_total})
	}

	backrest_ok := fmt.Sprintf("%.f", backrest.Metrics["task_status"].GroupedValues["backup"])
	backrest_ok = strings.Replace(backrest_ok, "0", "success", 1)
	backrest_ok = strings.Replace(backrest_ok, "-1", "unknown", 1)
	backrest_ok = strings.Replace(backrest_ok, "1", "error", 1)
	backrest_integrity := fmt.Sprintf("%.f", backrest.Metrics["task_status"].GroupedValues["check"])
	backrest_integrity = strings.Replace(backrest_ok, "0", "success", 1)
	backrest_integrity = strings.Replace(backrest_ok, "-1", "unknown", 1)
	backrest_integrity = strings.Replace(backrest_ok, "1", "error", 1)
	if backrest.Metrics["file_warning"].Value != 0 {
		backrest_integrity = "warning"
	}

	scraper_status, scraper_reason := common.MergeScrapersStatus(node_exporter, backrest)
	c.JSON(http.StatusOK, gin.H{
		"status":             scraper_status,
		"reason":             scraper_reason,
		"url":                "http://10.0.0.19",
		"backup_url":         "http://10.0.0.19:9898",
		"parity_status":      "TODO",
		"parity_timestamp":   "20240822T03:00:00Z",
		"parity_reason":      "Success",
		"backup_status":      backrest_ok,
		"backup_integrity":   backrest_integrity,
		"backup_bytes_total": backrest.Metrics["bytes_total"].Value,
		"backup_bytes_added": backrest.Metrics["bytes_added"].Value,
		"backup_diration":    backrest.Metrics["task_duration"].GroupedValues["backup"],
		"disk_total":         node_exporter.Metrics["fs_total"].Value,
		"disk_free":          node_exporter.Metrics["fs_free"].Value,
		"disks":              disks,
	})
}

func handleComponentJellyfin(c *gin.Context) {

	c.JSON(http.StatusOK, gin.H{
		"status":                     common.ReconcilerStatusNew,
		"reason":                     "OK",
		"jellyfin_url":               "http://10.0.0.19:8096",
		"jellyfin_watching":          "1",
		"jellyfin_movies":            "100",
		"jellyfin_shows":             "100",
		"jellyseer_url":              "https://requests.tv.buc.sh",
		"movies_downloaded":          "1023",
		"movies_total":               "123",
		"movies_url":                 "https://movies.tv.bus.sh",
		"shows_downloaded":           "100",
		"shows_total":                "100",
		"shows_url":                  "https://shows.tv.buc.sh",
		"downloads_running":          "1",
		"downloads_estimated_finish": "3600",
		"downloads_url":              "https://downloads.tv.buc.sh",
	})
}

func handleComponentSmarthome(c *gin.Context) {
	iot := reconciler.OpenwrtMetrics
	frigate := reconciler.FrigateMetrics
	ha := reconciler.HomeassistantMetrics

	carportcam_mac := "98:03:8e:59:09:7d"
	ng7_doorbell_shelly_mac := "30:76:f5:38:18:b4"
	wifi_rating := func(dbm float64) string {
		if dbm >= 0 { // invalid / missing entry (0 dBm is not a valid received signal)
			return "0"
		}
		percent := min(max(2*(dbm+100), 0), 100)
		return strconv.Itoa(int(percent / 20))
	}
	frigate_uptime, frigate_started := HumanUptime(frigate.Metrics["uptime"].Value)
	openwrt_uptime, openwrt_started := HumanUptime(iot.Metrics["uptime"].Value)
	// ha_uptime, ha_started := HumanUptime(iot.Metrics["uptime"].Value)

	status, reason := common.MergeScrapersStatus(iot, frigate, ha)
	c.JSON(http.StatusOK, gin.H{
		"status":                          status,
		"reason":                          reason,
		"openwrt_uptime":                  openwrt_uptime,
		"openwrt_started":                 openwrt_started,
		"accesspoint_up":                  iot.Metrics["accesspoint_up"].Value,
		"devices_dhcp_active":             iot.Metrics["dhcp_leases_active"].Value,
		"devices_wifi_active":             iot.Metrics["wifi_stations_active"].Value,
		"wifi_signal_carportcam":          wifi_rating(iot.Metrics["wifi_stations_signal"].GroupedValues[carportcam_mac]),
		"wifi_signal_ng7_doorbell_shelly": wifi_rating(iot.Metrics["wifi_stations_signal"].GroupedValues[ng7_doorbell_shelly_mac]),

		"frigate_camera_fps_carport": frigate.Metrics["camera_fps"].GroupedValues["carport"],
		"frigate_uptime":             frigate_uptime,
		"frigate_started":            frigate_started,

		"homeassistant_status_carport_camera":      ha.Metrics["entity_available"].GroupedValues["camera.carport"],
		"homeassistant_status_doorbell_ng7_shelly": ha.Metrics["entity_available"].GroupedValues["sensor.shelly_doorbell_ng7_schaltkasten_uptime"],
	})
}

// func handleComponentBastion(c *gin.Context) {
// 	c.JSON(http.StatusOK, gin.H{
// 		"status":                "OK",
// 		"reason":                "Success",
// 		"url":                   "http://10.0.0.22:9090",
// 		"service_dnf_automatic": "active",
// 		"last_update":           "20240822T06:00:00Z",
// 		"service_wireguard":     "active",
// 	})
// }

func handleComponentSyncthing(c *gin.Context) {
	syncthing := reconciler.SyncthingMetric
	devices := []gin.H{}
	for devId, metric_value := range syncthing.Metrics["device_connections"].GroupedValues {
		name, ok := SyncthingDeviceIdMapping[devId]
		status := "disconnected"
		if metric_value > 0 {
			status = "OK"
		}
		if ok && name != "__skip__" {
			devices = append(devices, gin.H{"display_name": SyncthingDeviceIdMapping[devId], "id": devId, "status": status})
		}
	}
	folders := []gin.H{}
	for folder, metric_value := range syncthing.Metrics["folder_state"].GroupedValues {
		folders = append(folders, gin.H{"display_name": folder, "status": SyncthingFolderStateMapping[int(metric_value)], "raw_status": metric_value})
	}

	c.JSON(http.StatusOK, gin.H{
		"status":      syncthing.GetStatus(),
		"reason":      syncthing.GetReason(),
		"url":         "http://syncthing.buc.sh",
		"restartable": syncthingReatartable(),
		"devices":     devices,
		"folders":     folders,
	})
}

func handleComponentCombinedKubernetes(c *gin.Context) {
	conf := common.GetServerConfig()
	evergreenData := reconciler.EvergreenMetric.Metrics
	prodData := reconciler.ProdMetric.Metrics

	c.JSON(http.StatusOK, gin.H{
		"status": reconciler.EvergreenMetric.GetStatus(),
		"reason": reconciler.EvergreenMetric.GetReason(),

		"evergreen_url": conf.Homelab.Evergreen.ConsoleUrl,
		"prod_url":      conf.Homelab.Prod.ConsoleUrl,
		"pod_healthy": evergreenData["num_pod_succeess"].Value +
			evergreenData["num_pod_running"].Value +
			prodData["num_pod_succeess"].Value +
			prodData["num_pod_running"].Value,
		"pod_total":   evergreenData["num_pod_total"].Value + prodData["num_pod_total"].Value,
		"pvc_healthy": evergreenData["num_pvc_bound"].Value + prodData["num_pvc_bound"].Value,
		"pvc_total":   evergreenData["num_pvc_total"].Value + prodData["num_pvc_total"].Value,
		"evergreen": gin.H{
			"pod_healthy": evergreenData["num_pod_succeess"].Value + evergreenData["num_pod_running"].Value,
			"pod_total":   evergreenData["num_pod_total"].Value,
			"pvc_healthy": evergreenData["num_pvc_bound"].Value,
			"pvc_total":   evergreenData["num_pvc_total"].Value,
		},
		"prod": gin.H{
			"pod_healthy": prodData["num_pod_succeess"].Value + prodData["num_pod_running"].Value,
			"pod_total":   prodData["num_pod_total"].Value,
			"pvc_healthy": prodData["num_pvc_bound"].Value,
			"pvc_total":   prodData["num_pvc_total"].Value,
		},
	})
}

func handleComponentCve(c *gin.Context) {
	cveReconciler := reconciler.CveReconciler
	if cveReconciler == nil {
		c.JSON(http.StatusOK, gin.H{
			"shown":   []any{},
			"unknown": []any{},
			"error":   "cve reconciler is not initialized yet",
		})
		return
	}

	shown, unknown := cveReconciler.GroupedView()
	errorMsg := ""
	if err := cveReconciler.CurrentError(); err != nil {
		// Served verbatim: a failed cycle can carry one reason per entry
		// (errors.Join, one line each) and the page banner renders them all.
		errorMsg = err.Error()
	}
	c.JSON(http.StatusOK, gin.H{
		"shown":   shown,
		"unknown": unknown,
		"error":   errorMsg,
	})
}

func handleCommandRestartSyncthing(c *gin.Context) {
	ApiLogger.Infoln("Restarting Syncthing...")
	config := common.GetServerConfig()
	req, _ := http.NewRequestWithContext(c.Request.Context(), http.MethodDelete, config.Homelab.Syncthing.RestartUrl, http.NoBody)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		ApiLogger.Error("Failed to call Syncthing-Helper Restart Hook: ", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"status": common.ReconcilerStatusError,
			"reason": err.Error(),
		})
	}

	c.DataFromReader(res.StatusCode, res.ContentLength, "application/json", res.Body, map[string]string{})
}

func syncthingReatartable() bool {
	return common.EnableFeatureInMode([]string{common.ServerModeDev, common.ServerModeInternal}, true, false)
}

func HumanUptime(uptimeSecs float64) (readable string, datetime string) {
	units := []struct {
		name string
		secs float64
	}{
		{"days", 86400},
		{"hours", 3600},
		{"min", 60},
		{"s", 1},
	}

	end := time.Now().Add(time.Duration(uptimeSecs * float64(time.Second) * -1))

	whole := int64(uptimeSecs)
	readable = fmt.Sprintf("%d s", whole)
	for _, u := range units {
		if uptimeSecs >= u.secs {
			readable = fmt.Sprintf("%d %s", whole/int64(u.secs), u.name)
			break
		}
	}

	datetime = end.Format("2006-01-02, 15:04:05")
	return readable, datetime
}
