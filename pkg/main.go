package main

import (
	"os"
	// Embed the IANA time zone database so zones resolve on Windows and in
	// minimal containers that have no system zoneinfo.
	_ "time/tzdata"

	"github.com/KairoX-DB/kairox-grafana-connector/pkg/plugin"
	"github.com/grafana/grafana-plugin-sdk-go/backend/datasource"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
)

func main() {
	// datasource.Manage runs the plugin gRPC server and creates one Datasource
	// per configured data source instance. The plugin ID must match src/plugin.json
	// and the executable name (gpx_kairox) must match plugin.json's "executable".
	if err := datasource.Manage("kairox-datasource", plugin.NewDatasource, datasource.ManageOpts{}); err != nil {
		log.DefaultLogger.Error(err.Error())
		os.Exit(1)
	}
}
