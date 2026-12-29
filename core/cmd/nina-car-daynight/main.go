// nina-car-daynight: the provider of VSS Vehicle.Cabin.Infotainment.HMI.DayNightMode (ivx-docs IVX-HMI-DAY v0.1 §4):
// day or night from the sun where the car is (carcore/daynight), published to the KUKSA Databroker every two seconds.
// Where the car is: the Vehicle Observer's area cell, a tenth of a degree (asked over Theia), else nothing: the last value
// held, night before any. Never the exact place: that is the navigation's alone (ivx manifests/addresses.yaml).
//
// Connected as the environment says (carcore/vss: IVX_VEHICLE_BROKER, _CA, _NAME, _TOKEN); its token may provide
// DayNightMode and nothing else. Its log has its start, the changes of day and night, whether the area is known, and the
// Databroker's coming and going, by a status word: never a position, a cell, an address or the token. Without IVX_VEHICLE_BROKER it ends at once with exit 2: this car has no Databroker.
package main

import (
	"context"
	"fmt"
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
	// the ledger's address of the Vehicle Observer (ivx manifests/vehicle_observer.art), as carcore/cabin has it
	observerType = 0xd0495201
	observerWait = time.Second
)

func main() {
	to, ok := vss.FromEnv()
	if !ok {
		fmt.Fprintln(os.Stderr, "nina-car-daynight: no Databroker in this car (IVX_VEHICLE_BROKER is not set)")
		os.Exit(2)
	}
	link, err := vss.Dial(to)
	if err != nil {
		fmt.Fprintln(os.Stderr, "nina-car-daynight:", err) // vss's errors name the file's role, never its content
		os.Exit(1)
	}
	defer link.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	observer := theia.Peer("vehicle_observer", theia.Addr{Type: observerType})
	// Theia's logger (THEIA_LOGGER: the supervisor's file for it), as every process of the car has it
	log := theia.NewProcess("nina_daynight").Node("nina_daynight", theia.Addr{}).Log()
	log.Info("started: it gives DayNightMode, from the sun over the Vehicle Observer's area", "until_known", daynight.Night)
	away, known, told := "", false, false
	tick := time.NewTicker(daynight.Every)
	defer tick.Stop()
	daynight.Run(ctx, daynight.Sources{
		Area: func(ctx context.Context) daynight.Place {
			p := area(ctx, observer)
			if p.Known != known {
				known = p.Known
				if known {
					log.Info("the area is known")
				} else {
					log.Warn("the Vehicle Observer gives no area any more: the last one stands")
				}
			} else if !known && !told {
				log.Warn("the Vehicle Observer gives no area yet: it is night until it does")
			}
			told = true
			return p
		},
		Publish: func(ctx context.Context, m daynight.Mode) error {
			err := link.PublishString(ctx, pathMode, string(m))
			if err == nil && away != "" {
				log.Info("the Databroker takes it again")
				away = ""
			}
			return err
		},
		Changed: func(m daynight.Mode) { log.Info("it is " + string(m)) },
		Failed: func(err error) {
			if word := status.Code(err).String(); word != away { // once per kind, not every two seconds
				log.Warn("the Databroker does not take it", "status", word)
				away = word
			}
		},
		Now: time.Now,
	}, tick.C)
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
