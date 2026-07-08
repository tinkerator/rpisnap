# rpisnap

## Overview

This is a small go tool to host a webcam view of the RPi attached
camera. Go is used to host the webserver, Python3 is used to interact
directly with the camera.

## Install pre-requisites

```
$ sudo apt update
$ sudo apt upgrade
$ sudo apt install python3-picamera2
$ sudo shutdown -r now
```

## Build an install tools

```
$ git clone https://github.com/tinkerator/rpisnap.git
$ cd rpisnap
$ GOARCH=arm64 go build serve/rpisnapper.go
```

Copy the two programs `rpisnapper` and `py/rpisnap.py` to your
RPi. The first time you run the program use the `--debug` argument:

```
$ sudo setcap cap_net_bind_service=ep ./rpisnapper
$ ./rpisnapper --debug
```

Then, point your browser at your pi's http://piaddress/ to see the
camera taking pictures. The accompanying client package can obtain and
provide support for manipulating images from the camera in realtime.
