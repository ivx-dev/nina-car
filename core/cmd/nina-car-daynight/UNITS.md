# Day and night in a car: the units (for the image)

What the image needs for IVX-HMI-DAY v0.1 (ivx-docs), as this branch and ivx-hmi `nina-qt` have it. Values in `<>` are
the image's: the Databroker's address, its certificate, and the token files. None of them goes into a repository.

## The provider: a new unit, `nina-car-daynight.service`

Built from this module like her core, without cgo (`CGO_ENABLED=0 go build ./cmd/nina-car-daynight`).

    [Unit]
    Description=Day and night for the car's screen (VSS Vehicle.Cabin.Infotainment.HMI.DayNightMode)
    Wants=network-online.target
    After=network-online.target systemd-modules-load.service

    [Service]
    ExecStart=/usr/bin/nina-car-daynight
    DynamicUser=yes
    Environment=IVX_VEHICLE_BROKER=<host:port>
    Environment=IVX_VEHICLE_BROKER_CA=<its CA file> IVX_VEHICLE_BROKER_NAME=<the name in its certificate>
    # the token: provide DayNightMode, read Vehicle.CurrentLocation.Latitude and .Longitude, nothing else
    LoadCredential=vehicle-token:<the provider's token file, 0600 root>
    Environment=IVX_VEHICLE_BROKER_TOKEN=%d/vehicle-token
    Restart=always
    RestartSec=2
    # 2: no Databroker in this car (IVX_VEHICLE_BROKER unset); starting again does not help
    RestartPreventExitStatus=2
    NoNewPrivileges=yes
    ProtectSystem=strict
    ProtectHome=yes
    PrivateTmp=yes

    [Install]
    WantedBy=multi-user.target

Without a position on the Databroker it asks the Vehicle Observer's area cell over Theia (TIPC: hence
systemd-modules-load). Its log: DAY/NIGHT changes and the Databroker's coming and going by a status word only.

## Her core: `nina-car-core.service`, three changes

    ExecStart=... -panel-group -pages unix:/run/nina/pages.sock -pages-group nina
    Environment=IVX_VEHICLE_BROKER=<host:port>
    Environment=IVX_VEHICLE_BROKER_CA=<its CA file> IVX_VEHICLE_BROKER_NAME=<the name in its certificate>
    # the token: read Vehicle.Cabin.Infotainment.HMI.DayNightMode, nothing else
    LoadCredential=vehicle-token:<her core's token file, 0600 root>
    Environment=IVX_VEHICLE_BROKER_TOKEN=%d/vehicle-token

- The door's socket is in her RuntimeDirectory (`/run/nina`, 0750), 0660 in her group `nina`. That is the group her
  panel's socket already uses (`-panel-group`), which the System UI's user, Nina Qt's, is in. Nothing else is in it.
  Never a port.
- In a car the door carries her settings page alone (`-pages-group`). Nina Qt asks it `/api/appearance` and takes its
  `appearance` events, and nothing else (ivx-hmi `nina-qt/qt/src/doorlook.h`).
- Without IVX_VEHICLE_BROKER her core hears no DayNightMode; the appearance setting still works, and Auto stays dark.

## Nina Qt: her manifest

`share/ivx/components/nina.json` gains `env.NINA_PAGES` = `unix:/run/nina/pages.sock` (CMake `-DNINA_IVX_PAGES`). It must
be the same path as her core's `-pages`.

## The Databroker's rights (ivx `manifests/addresses.yaml`)

| who | provide | read |
|---|---|---|
| nina-car-daynight | Vehicle.Cabin.Infotainment.HMI.DayNightMode | Vehicle.CurrentLocation.Latitude, .Longitude |
| nina-car-core | (none) | Vehicle.Cabin.Infotainment.HMI.DayNightMode |

`%d` (the credentials' folder) needs systemd 248 or later. With an older one, give each a plain path that only its user
can read.
