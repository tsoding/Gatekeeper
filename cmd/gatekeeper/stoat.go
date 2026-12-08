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
	"reflect"
	"time"
)

const StoatAdminId = "01M1SWAZMKB4HSD5DRXAFVV66G"

type StoatEnvironment struct {
	Conn *StoatConn
	m StoatMessage
}

func (env *StoatEnvironment) AtAdmin() string {
	return fmt.Sprintf("<@%s>", StoatAdminId)
}

func (env *StoatEnvironment) AtAuthor() string {
	return fmt.Sprintf("<@%s>", env.m.User.Id)
}

func (env *StoatEnvironment) UniversalPlatformAgnosticUserID() string {
	return "stoat#"+env.m.User.Id
}

func (env *StoatEnvironment) IsAuthorAdmin() bool {
	return env.m.User.Id == StoatAdminId;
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
	req, err := http.NewRequest("POST", fmt.Sprintf("https://api.stoat.chat/channels/%s/messages", env.m.Channel), bytes.NewReader(bs))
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
	st.Client.CloseIdleConnections()
	st.Events.Close()
}

type StoatPing struct {
	Type string `json:"type"`
	Data int `json:"data"`
}

type StoatAuthenticate struct {
	Type string `json:"type"`
	Token string `json:"token"`
}

type StoatBotInformation struct {
	Owner string `json:"owner"`
}

type StoatUser struct {
	Id string `json:"_id"`
	Username string `json:"username"`
	Bot StoatBotInformation `json:"bot"`
}

type StoatMessage struct {
	Content string `json:"content"`
	User StoatUser `json:"user"`
	Channel string `json:"channel"`
	Author string `json:"author"`
}

type StoatReady struct {
	Users []StoatUser `json:"users"`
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

	err = stoatConn.Events.WriteJSON(StoatAuthenticate{
		Type: "Authenticate",
		Token: stoatConn.Token,
	})

	if err != nil {
		log.Printf("Could not authenticate Stoat events: %v\n", err);
		return nil, false;
	}

	go func() {
		for {
			err := stoatConn.Events.WriteJSON(StoatPing{
				Type: "Ping",
				Data: 69420,
			})
			if err != nil {
				log.Printf("stoat: WriteJSON failed: %v\n", err);
				return
			}
			time.Sleep(15 * time.Second)
		}
	}()

	go func() {
		for {
			var event any
			err := stoatConn.Events.ReadJSON(&event)
			if err != nil {
				log.Printf("stoat: ReadJSON failed: %v\n", err);
				return
			}

			eventType := getTypeField(event)
			//log.Printf("eventType = %v\n", eventType);

			switch eventType {
			case "Ready":
				var ready StoatReady
				mapGenericToTyped(event, &ready)
				//log.Printf("stoat: ready = %#v\n", ready);
			case "Message":
				var message StoatMessage
				mapGenericToTyped(event, &message);
				//log.Printf("stoat: message = %#v\n", message);
				if message.User.Bot.Owner == "" {
					command, ok := parseCommand(message.Content)
					if ok {
						EvalCommand(db, command, &StoatEnvironment{
							m: message,
							Conn: &stoatConn,
						});
					} else {
						if db != nil {
							internal.FeedMessageToCarrotson(db, message.Content)
						}
					}
				}
			}
		}
	}()

	return &stoatConn, true
}

func getTypeField(a any) string {
	b, ok := a.(Object)
	if !ok {
		return ""
	}

	c, ok := b["type"];
	if !ok {
		return ""
	}

	d, ok := c.(string)
	if !ok {
		return ""
	}

	return d
}

func mapGenericToTyped(data any, v any) {
	mapGenericToTypedInternal(data, reflect.ValueOf(v))
}

func mapGenericToTypedInternal(data any, rv reflect.Value) {
	if rv.Kind() != reflect.Pointer {
		return
	}
	rv = rv.Elem()

	if rv.Kind() == reflect.Struct {
		dataObject, ok := data.(Object);
		if !ok {
			return
		}

		rt := rv.Type();
		for i := 0; i < rv.NumField(); i += 1 {
			fieldName := rt.Field(i).Tag.Get("json")
			dataValue, ok := dataObject[fieldName];
			if ok {
				mapGenericToTypedInternal(dataValue, rv.Field(i).Addr())
			}
		}

		return
	}

	if rv.Kind() == reflect.String {
		dataString, ok := data.(string)
		if !ok {
			return
		}
		rv.SetString(dataString)
		return
	}

	if rv.Kind() == reflect.Slice {
		dataSlice, ok := data.(Array)
		if !ok {
			return
		}
		for i := range dataSlice {
			elem := reflect.New(rv.Type().Elem());
			mapGenericToTypedInternal(dataSlice[i], elem)
			rv.Set(reflect.Append(rv, elem.Elem()))
		}
		return
	}

	//panic(fmt.Sprintf("TODO: %v", rv.Kind()))
}

// TODO: stoat: automatic reconnect 
// TODO: stoat: some sort of Discord -> Stoat emote translator
// TODO: stoat: migrate emotes from Discord to Stoat
// TODO: discord: explore the Discord dedicated command mechanism
// TODO: discord: consider getting rid of discordgo and work with Discord API directly like we do with Stoat
