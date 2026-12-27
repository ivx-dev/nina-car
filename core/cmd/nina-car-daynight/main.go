// nina-car-daynight: the provider of VSS Vehicle.Cabin.Infotainment.HMI.DayNightMode (ivx-docs IVX-HMI-DAY v0.1 §4):
// day or night from the sun where the car is (carcore/daynight), published to the KUKSA Databroker every two seconds.
// Where the car is: Vehicle.CurrentLocation.Latitude and .Longitude from the Databroker, else the Vehicle Observer's
// area cell (asked over Theia), else nothing: the last value held, night before any.
//
// Connected as the environment says (carcore/vss: IVX_VEHICLE_BROKER, _CA, _NAME, _TOKEN); its token may provide
// DayNightMode and read the two position paths and nothing else (ivx manifests/addresses.yaml). Its log has the changes
// of day and night and the Databroker's coming and going, by a status word: never a position, a cell, an address or the
// token. Without IVX_VEHICLE_BROKER it ends at once with exit 2: this car has no Databroker.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	theia "github.com/perotheia/theia/go"
	"google.golang.org/grpc/status"

	"github.com/nina-ai-dev/nina-car/core/carcore/daynight"
	vo "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/vehicle_observer"
	"github.com/nina-ai-dev/nina-car/core/carcore/vss"
)

const (
	pathMode = "Vehicle.Cabin.Infotainment.HMI.DayNightMode"
	pathLat  = "Vehicle.CurrentLocation.Latitude"
	pathLon  = "Vehicle.CurrentLocation.Longitude"
	// the ledger's address of the Vehicle Observer (ivx manifests/vehicle_observer.art), as carcore/cabin has it
	observerType = 0xd0495201
	observerWait = time.Second
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("nina-car-daynight: ")
	to, ok := vss.FromEnv()
	if !ok {
		fmt.Fprintln(os.Stderr, "nina-car-daynight: no Databroker in this car (IVX_VEHICLE_BROKER is not set)")
		os.Exit(2)
	}
	link, err := vss.Dial(to)
	if err != nil {
		log.Fatal(err) // vss's errors name the file's role, never its content
	}
	defer link.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go listen(ctx, link)
	observer := theia.Peer("vehicle_observer", theia.Addr{Type: observerType})
	away := ""
	tick := time.NewTicker(daynight.Every)
	defer tick.Stop()
	daynight.Run(ctx, daynight.Sources{
		Fix: func() daynight.Place {
			lat, ok1 := link.Double(pathLat)
			lon, ok2 := link.Double(pathLon)
			return daynight.Place{Lat: lat, Lon: lon, Known: ok1 && ok2}
		},
		Area: func(ctx context.Context) daynight.Place { return area(ctx, observer) },
		Publish: func(ctx context.Context, m daynight.Mode) error {
			err := link.PublishString(ctx, pathMode, string(m))
			if err == nil && away != "" {
				log.Printf("the Databroker takes it again")
				away = ""
			}
			return err
		},
		Changed: func(m daynight.Mode) { log.Printf("%s", m) },
		Failed: func(err error) {
			if word := status.Code(err).String(); word != away { // once per kind, not every two seconds
				log.Printf("the Databroker does not take it: %s", word)
				away = word
			}
		},
		Now: time.Now,
	}, tick.C)
}

// listen keeps the position heard, subscribing again after a break.
func listen(ctx context.Context, link *vss.Link) {
	for ctx.Err() == nil {
		_ = link.Listen(ctx, []string{pathLat, pathLon}, nil) // a break is the Databroker's coming and going: Publish says it
		select {
		case <-ctx.Done():
		case <-time.After(daynight.Every):
		}
	}
}

// area: the observer's area cell, if it has one.
func area(ctx context.Context, observer *theia.Ref) daynight.Place {
	c, cancel := context.WithTimeout(ctx, observerWait)
	defer cancel()
	a, err := theia.Call[*vo.CarArea](c, observer, &vo.CarAreaGet{})
	if err != nil || len(a.GetCell()) == 0 {
		return daynight.Place{}
	}
	cell := a.GetCell()[0]
	return daynight.Place{Lat: float64(cell.GetLatitudeTenths()) / 10, Lon: float64(cell.GetLongitudeTenths()) / 10, Known: true}
}
