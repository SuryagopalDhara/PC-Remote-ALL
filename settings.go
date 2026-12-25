//go:build windows || linux || darwin

package main

import (
	"errors"
	"time"
)

func (r *receiver) change(k, p, newPassword string) error {
	r.Lock()
	defer r.Unlock()
	c := r.cfg
	switch k {
	case "Start", "Welcome", "Skip":
		on := k == "Welcome" || k == "Start" && !r.view.Start
		if k != "Skip" {
			if e := startup(on); e != nil {
				return e
			}
			r.view.Start = on
		}
		c.Welcomed = true
	case "Apps":
		c.Apps = !c.Apps
	case "Media":
		c.Media = !c.Media
	case "Discover":
		c.Discover = !c.Discover
	case "BootLock":
		c.BootLock = !c.BootLock
	case "Disconnect":
		r.drop()
		return nil
	case "Lock":
		if c.Locked && len(c.Hash) > 0 {
			return errors.New("Enter the receiver password.")
		}
		c.Locked = !c.Locked
	case "Unlock":
		if !c.Locked || !c.matches(p, r.pin, true) {
			return errors.New("Incorrect receiver password.")
		}
		c.Locked = false
	case "Password":
		if c.Locked {
			return errors.New("Unlock before changing the password.")
		}
		if len(c.Hash) > 0 && !c.matches(p, r.pin, true) {
			return errors.New("Incorrect receiver password.")
		}
		if e := c.set(newPassword); e != nil {
			return e
		}
	default:
		return errors.New("Invalid option.")
	}
	if e := save(c); e != nil {
		return errors.New("Could not save this preference.")
	}
	if k == "Password" || (c.Locked && r.view.Peer == "") {
		r.drop()
	}
	if k == "Unlock" || k == "Password" {
		r.failures = 0
		r.pauseUntil = time.Time{}
	}
	if c.Media != r.cfg.Media || c.Apps != r.cfg.Apps {
		r.telemetry = statusPacket{Volume: -1}
	}
	r.cfg = c
	return nil
}
