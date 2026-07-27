#!/usr/bin/python3
#
# Camera control via stdin/stdout each command returns "done"
#
# The camera is ready when it says "ready".
#
# Supported stdin commands:
#
#   - snap = take a picture
#            The resulting photo is always written to /run/user/1000/image.jpg
#            and will remain there until another photo taken.
#   - focus <num> = set focus to 100/<num> cm.
#   - gain <num> = set gain to <num>.
#   - shutter <num> = set shutter time to <num> usec.
#   - vflip <0|1> = set vflip of images.
#   - hflip <0|1> = set hflip of images.

import picamera2
from libcamera import controls
from libcamera import Transform
import time
import argparse
import sys

parser = argparse.ArgumentParser(description="RPi camera on demand program.")
parser.add_argument("--focus", type=float, default=4.0, help="specify focus ~100/focus cm")
parser.add_argument("--gain", type=float, default=2.0, help="specify gain in ? units")
parser.add_argument("--shutter", type=int, default=30000, help="specify default exposure in usec")
parser.add_argument("--vflip", type=int, default=0, help="vertically flip image")
parser.add_argument("--hflip", type=int, default=0, help="horizontally flip image")
args = parser.parse_args()

print(f"Focus (1/m): {args.focus}", flush=True)
print(f"Shutter (usec): {args.shutter}", flush=True)
print(f"Gain: {args.gain}", flush=True)
print(f"H-Flip: {args.hflip}", flush=True)
print(f"V-Flip: {args.vflip}", flush=True)

hflip = args.hflip
vflip = args.vflip

camera = picamera2.Picamera2()
config = camera.create_still_configuration(
    main={"size": (2304, 1296)},
    transform=Transform(hflip=hflip, vflip=vflip))
camera.configure(config)

camera.start()
camera.set_controls({
    "AfMode": controls.AfModeEnum.Manual,
    "LensPosition": args.focus,
    "ExposureTime": args.shutter,
    "AnalogueGain": args.gain})

metadata = camera.capture_file('/run/user/1000/image.jpg')
print(f"current focus: {metadata['LensPosition']}", flush=True)
print(f"current shutter speed (usec): {metadata['ExposureTime']}", flush=True)
print(f"current gain: {metadata['AnalogueGain']}", flush=True)
print("ready", flush=True)

for line in sys.stdin:
    cmd = line.strip().split(' ')
    if cmd[0] == 'snap':
        camera.capture_file('/run/user/1000/image.jpg')
    elif cmd[0] == 'focus':
        focus = float(cmd[1])
        camera.set_controls({"AfMode": controls.AfModeEnum.Manual, "LensPosition": focus})
    elif cmd[0] == 'shutter':
        speed = int(cmd[1])
        camera.set_controls({"ExposureTime": speed})
    elif cmd[0] == 'gain':
        gain = float(cmd[1])
        camera.set_controls({"AnalogueGain": gain})
    elif cmd[0] == 'vflip':
        val = int(cmd[1])
        if val != vflip:
            vflip = val
            camera.stop()
            config = camera.camera_configuration()
            config["transform"] = Transform(hflip=hflip, vflip=vflip)
            camera.configure(config)
            camera.start()

    elif cmd[0] == 'hflip':
        val = int(cmd[1])
        if val != hflip:
            hflip = val
            camera.stop()
            config = camera.camera_configuration()
            config["transform"] = Transform(hflip=hflip, vflip=vflip)
            camera.configure(config)
            camera.start()

    else:
        print(f"unrecognized command: {cmd[0]}", flush=True)

    print("done", flush=True)
