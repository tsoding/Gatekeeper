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
const StoatEventsEndpoint = "wss://events.stoat.chat"
const StoatBackoffLimit = 250_000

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
	if st.Events != nil {
		st.Events.Close()
	}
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
	stoatConn := new(StoatConn)

	stoatConn.Token = os.Getenv("GATEKEEPER_STOAT_TOKEN");
	if stoatConn.Token == "" {
		log.Println("No GATEKEEPER_STOAT_TOKEN envar is provided");
		return nil, false
	}

	eventsReconnected := make(chan *websocket.Conn)
	ticker := time.NewTicker(20 * time.Second);

	go func() {
		var events *websocket.Conn = nil
		for {
			select {
			case <- ticker.C:
				if events != nil {
					err := events.WriteJSON(StoatPing{
						Type: "Ping",
						Data: 69420,
					})
					if err != nil {
						log.Printf("stoat: WriteJSON failed: %v\n", err);
						// return // It's okay though, just keep pinging
					}
				}
			case newEvents := <- eventsReconnected:
				events = newEvents
			}
		}
	}()

	go func() {
		var wait time.Duration = 0;
		reconnecting := false;
		for {
			if reconnecting {
				log.Printf("stoat: reconnecting in %d seconds", wait);
			}
			time.Sleep(wait * time.Second)
			reconnecting = true

			var err error

			stoatConn.Events, _, err = websocket.DefaultDialer.Dial(StoatEventsEndpoint, nil)
			if err != nil {
				log.Printf("stoat: Could not connect to the events endpoint %v: %v\n", StoatEventsEndpoint, err);
				exponentialBackoff(&wait);
				continue
			}
			log.Printf("stoat: connected to the events endpoint: %v\n", StoatEventsEndpoint);

			err = stoatConn.Events.WriteJSON(StoatAuthenticate{
				Type: "Authenticate",
				Token: stoatConn.Token,
			})

			if err != nil {
				log.Printf("Could not authenticate Stoat events: %v\n", err);
				exponentialBackoff(&wait)
				continue
			}
			log.Printf("stoat: events endpoint has been requested to authenticate us: %v\n", StoatEventsEndpoint);

			eventsReconnected <- stoatConn.Events

			for {
				var event any
				err := stoatConn.Events.ReadJSON(&event)
				if err != nil {
					log.Printf("stoat: ReadJSON failed: %v\n", err);
					break
				}

				eventType := getTypeField(event)
				//log.Printf("eventType = %v\n", eventType);

				switch eventType {
				case "Ready":
					var ready StoatReady
					mapGenericToTyped(event, &ready)
					wait = 0 // Success!
					log.Printf("stoat: events endpoint authenticated\n");
				case "Message":
					var message StoatMessage
					mapGenericToTyped(event, &message);
					//log.Printf("stoat: message = %#v\n", message);
					if message.User.Bot.Owner == "" {
						command, ok := parseCommand(message.Content)
						if ok {
							EvalCommand(db, command, &StoatEnvironment{
								m: message,
								Conn: stoatConn,
							});
						} else {
							if db != nil {
								internal.FeedMessageToCarrotson(db, message.Content)
							}
						}
					}
				}
			}
		}
	}()

	return stoatConn, true
}

func exponentialBackoff(wait *time.Duration) {
	if *wait <= 0 {
		*wait = 1
	} else if (*wait)*2 < StoatBackoffLimit {
		*wait *= 2
	}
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

	//panic(fmt.Sprintf("UNSUPPORTED KIND: %v", rv.Kind()))
}

// TASK(20261209-015257): stoat: some sort of Discord -> Stoat emote translator
// TASK(20261209-015307): stoat: migrate emotes from Discord to Stoat
