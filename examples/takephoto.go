// Program takephoto requests a photo from the rpisnapper server using
// the rpicam service client.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"zappem.net/pub/net/rpisnap"
)

var (
	proto = flag.String("proto", "http", "protocol for fetch (defaults to insecure http)")
	addr  = flag.String("addr", "picam1", "camera's base network address")
	wait  = flag.Bool("wait", false, "request a strictly new picture be obtained")
	dest  = flag.String("dest", "image.jpg", "name of downloaded image")
)

func main() {
	flag.Parse()

	ctx := context.Background()
	c := rpisnap.New(fmt.Sprint(*proto, "://", *addr))

	var data []byte
	var err error
	if *wait {
		data, err = c.NewFetch(ctx, "/image.jpg")
	} else {
		data, err = c.Fetch(ctx, "/image.jpg")
	}
	if err != nil {
		log.Fatalf("failed to obtain image: %v", err)
	}
	if err = os.WriteFile(*dest, data, 0644); err != nil {
		log.Fatalf("failed to write %q: %v", *dest, err)
	}
}
