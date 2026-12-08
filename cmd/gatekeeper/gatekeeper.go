package main

import (
	"os"
	"os/signal"
	"syscall"
	"log"
	"time"
	"math/rand"
	"github.com/tsoding/gatekeeper/internal"
)

type Object = map[string]interface{}
type Array = []interface{}

func main() {
	rand.Seed(time.Now().UnixNano())

	// PostgreSQL //////////////////////////////
	db := internal.StartPostgreSQL()
	if db == nil {
		log.Println("Starting without PostgreSQL. Commands that require it won't work.")
	} else {
		defer db.Close()
	}

	// Discord //////////////////////////////
	dg, err := startDiscord(db)
	if err != nil {
		log.Println("Could not open Discord connection:", err);
	} else {
		defer dg.Close();
	}

	PollOverdueReminders(db, dg)

	// Sowon2 //////////////////////////////
	sowon2Msgs, ok := startSowon2Control();
	if !ok {
		log.Println("Could not start the Sowon2 Control");
	}

	// Twitch //////////////////////////////
	tw, ok := startTwitch(db, sowon2Msgs);
	if !ok {
		log.Println("Could not open Twitch connection");
	} else {
		defer tw.Close()
	}

	// Stoat //////////////////////////////
	st, ok := startStoat(db);
	if !ok {
		log.Println("Could not open Stoat connection")
	} else {
		defer st.Close()
	}

	// Wait here until CTRL-C or other term signal is received.
	log.Println("Bot is now running.  Press CTRL-C to exit.")
	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM, os.Interrupt, os.Kill)
	<-sc
}
