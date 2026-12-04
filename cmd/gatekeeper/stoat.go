package main

import (
	"database/sql"
	"os"
	"log"
	"fmt"
	_"strings"
	"bytes"
	"net/http"
	"github.com/gorilla/websocket"
	"encoding/json"
	"github.com/tsoding/gatekeeper/internal"
)

const StoatAdminId = "01M1SWAZMKB4HSD5DRXAFVV66G"

type StoatEnvironment struct {
	Conn *StoatConn
	UserId string
}

func (env *StoatEnvironment) AtAdmin() string {
	return fmt.Sprintf("<@%s>", StoatAdminId)
}

func (env *StoatEnvironment) AtAuthor() string {
	return fmt.Sprintf("<@%s>", env.UserId)
}

func (env *StoatEnvironment) UniversalPlatformAgnosticUserID() string {
	return "stoat#"+env.UserId
}

func (env *StoatEnvironment) IsAuthorAdmin() bool {
	return env.UserId == StoatAdminId;
}

func (env *StoatEnvironment) AsDiscord() *DiscordEnvironment {
	return nil
}

func (env *StoatEnvironment) SendMessage(content string) {
	message := map[string]string{}
	message["content"] = content

	bs, err := json.Marshal(message)
	if err != nil {
		log.Printf("Could not serialize stoat message: %v\n", err);
		return
	}
	req, err := http.NewRequest("POST", "https://api.stoat.chat/channels/01M1SWHHJCSVDJZE8CN8GT0YHQ/messages", bytes.NewReader(bs))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Bot-Token", env.Conn.Token)
	_, err = env.Conn.Client.Do(req)
	if err != nil {
		log.Printf("Error sending stoat message: %v\n", err);
	}
}

type StoatConn struct {
	Token string
	Client http.Client
	Events *websocket.Conn
}

func (st *StoatConn) Close() {
}

type Authenticate struct {
	Type string `json:"type"`
	Token string `json:"token"`
}

type Event struct {
	Type string `json:"type"`
}

type Message struct {
	Type string `json:"type"`
	Content string `json:"content"`
}

func startStoat(db *sql.DB) (*StoatConn, bool) {
	stoatConn := StoatConn{}

	stoatConn.Token = os.Getenv("GATEKEEPER_STOAT_TOKEN");
	if stoatConn.Token == "" {
		log.Println("No GATEKEEPER_STOAT_TOKEN envar is provided");
		return nil, false
	}

	var err error

	stoatConn.Events, _, err = websocket.DefaultDialer.Dial("wss://events.stoat.chat", nil)
	if err != nil {
		log.Printf("Could not connect to Stoat events: %v\n", err);
		return nil, false
	}

	err = stoatConn.Events.WriteJSON(Authenticate{
		Type: "Authenticate",
		Token: stoatConn.Token,
	})

	if err != nil {
		log.Printf("Could not authenticate Stoat events: %v\n", err);
		return nil, false;
	}

	go func() {
		for {
			var event interface{}
			err := stoatConn.Events.ReadJSON(&event)
			if err != nil {
				log.Println("read:", err)
				return
			}

			type Object = map[string]interface{}
			type Array = []interface{}

			if event.(Object)["type"] == "Message" {
				content := event.(Object)["content"].(string)
				user	:= event.(Object)["user"]
				id		:= user.(Object)["_id"].(string)

				if id != "01M1T5DSKVR01428W4PF3FZKBJ" {
					command, ok := parseCommand(content)
					if ok {
						EvalCommand(db, command, &StoatEnvironment{
							UserId: id,
							Conn: &stoatConn,
						});
					} else {
						if db != nil {
							internal.FeedMessageToCarrotson(db, content)
						}
					}
				}
			}
		}
	}()

	return &stoatConn, true
}

// TODO: stoat: unhardcode response channel
// TODO: stoat: unhardcode bot's user id (probably take it from the response of the authentication)
// TODO: stoat: ping the events websocket channel
// TODO: stoat: some sort of Discord -> Stoat emote translator
// TODO: stoat: migrate emotes from Discord to Stoat
// TODO: discord: explore the Discord dedicated command mechanism
// TODO: discord: consider getting rid of discordgo and work with Discord API directly like we do with Stoat
