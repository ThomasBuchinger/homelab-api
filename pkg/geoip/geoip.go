package geoip

import (
	"log"
	"net/netip"
	"os"
	"path"

	geoip "github.com/oschwald/geoip2-golang/v2"
	"github.com/thomasbuchinger/homelab-api/pkg/common"
	"go.uber.org/zap"
)

var database *geoip.Reader
var geoipLogger *zap.SugaredLogger

type GeoipLookup struct {
	ip        string
	Country   string
	CityName  string
	Latitude  float64
	Longitude float64
}

func LookupIP(ip string) (GeoipLookup, error) {
	closeFunc, err := openGeoipDatabase()
	if err != nil {
		geoipLogger.Error("Cannot open GeoIP Database: ")
		return GeoipLookup{ip: ip, Country: "--", CityName: "--", Latitude: 0, Longitude: 0}, err
	}
	defer closeFunc()

	// v2 requires a netip.Addr; ParseAddr errors on invalid input
	ip_addr, err := netip.ParseAddr(ip)
	if err != nil {
		log.Printf("Error parsing IP: %v\n", err)
		return GeoipLookup{ip: ip, Country: "--", CityName: "--", Latitude: 0, Longitude: 0}, err
	}
	ip_addr = ip_addr.Unmap()

	record, err := database.City(ip_addr)
	if err != nil {
		log.Printf("Error parsing IP: %v\n", err)
		return GeoipLookup{ip: ip, Country: "--", CityName: "--", Latitude: 0, Longitude: 0}, err
	}

	var latitude, longitude float64
	if record.Location.Latitude != nil {
		latitude = *record.Location.Latitude
	}
	if record.Location.Longitude != nil {
		longitude = *record.Location.Longitude
	}

	ret := GeoipLookup{
		ip:        ip,
		Country:   record.Country.ISOCode,
		CityName:  record.City.Names.English,
		Latitude:  latitude,
		Longitude: longitude,
	}

	geoipLogger.Debugf("Geoip: lookup '%s' | %v - %v - %v/%v\n", ip, ret.Country, ret.CityName, ret.Latitude, ret.Longitude)

	return ret, nil

}
func LookupCountryCode(ip string) (string, error) {
	ret, err := LookupIP(ip)
	return ret.Country, err
}

func openGeoipDatabase() (func() error, error) {
	geoipLogger = common.GetServerConfig().RootLogger.Named("GeoIP")

	database_path := getGeoipDatabasePath()
	var err error
	database, err = geoip.Open(database_path)
	if err != nil {
		return nil, err
	}

	return database.Close, nil
}

func FeatureGeoipEnabled() bool {
	_, err := os.Stat(getGeoipDatabasePath())
	return err == nil
}

func getGeoipDatabasePath() string {
	database_path := "geoip/GeoLite2-City.mmdb"
	if !path.IsAbs(database_path) {
		database_path = path.Clean("../../" + database_path)
	}
	return database_path
}
