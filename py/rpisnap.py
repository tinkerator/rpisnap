#!/usr/bin/python3
#
# Camera control via stdin/stdout each command returns "done"
#
# The camera is ready when it says "ready".
#
# Supported commands:
#
#   - snap = take a picture
#            The resulting photo is always written to /run/user/1000/image.jpg
#            and will remain there until another photo taken.
#   - focus <num> = set focus to 1m/<num>.

import picamera2
from libcamera import controls
import time
import argparse
import sys

parser = argparse.ArgumentParser(description="RPi camera on demand program.")
parser.add_argument("--focus", type=float, default=4.0, help="specify focus ~1.0/focus m")
args = parser.parse_args()
print(f"Focus: {args.focus}", flush=True)

camera = picamera2.Picamera2()
camera.configure(camera.create_still_configuration(main={"size": (2304, 1296)}))
camera.start()
camera.set_controls({"AfMode": controls.AfModeEnum.Manual, "LensPosition": args.focus})

metadata = camera.capture_file('/run/user/1000/image.jpg')
print(f"shutter speed (usec): {metadata['ExposureTime']}", flush=True)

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
    else:
        continue
    print("done", flush=True)
