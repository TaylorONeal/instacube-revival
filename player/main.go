package main

import (
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"os"
	"time"
)

var version = "dev"

func loadImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}

func main() {
	info := flag.Bool("info", false, "print fb info")
	drawP := flag.String("draw", "", "draw one image and exit")
	fade := flag.String("fade", "", "crossfade from -draw image to this one")
	ver := flag.Bool("version", false, "print version")
	flag.Parse()
	if *ver {
		fmt.Println(version)
		return
	}
	log.SetFlags(log.LstdFlags)
	if *info || *drawP != "" {
		fb, err := OpenFB("/dev/graphics/fb0")
		if err != nil {
			fb, err = OpenFB("/dev/fb0")
		}
		if err != nil {
			fmt.Println("fb:", err)
			os.Exit(1)
		}
		fmt.Println(fb.Info())
		if *drawP != "" {
			t0 := time.Now()
			img, err := loadImage(*drawP)
			if err != nil {
				fmt.Println("decode:", err)
				os.Exit(1)
			}
			fr := fb.FromImage(img)
			fmt.Println("decode+convert", time.Since(t0))
			fb.Backlight(true)
			fb.Show(fr)
			if *fade != "" {
				img2, err := loadImage(*fade)
				if err == nil {
					time.Sleep(2 * time.Second)
					t1 := time.Now()
					fb.Crossfade(fr, fb.FromImage(img2), 800*time.Millisecond)
					fmt.Println("fade", time.Since(t1))
				}
			}
		}
		return
	}
	runPlayer()
}
