package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Measure — подробный замер одного сервера или пути: до самого сервера, до сайта через него, рукопожатие, ответ. Каждая цифра
// приходит от ядра вместе с тем, что она значит; чего измерить нельзя, того в ответе нет. id — сервер, группа или «direct».
func (b *Backend) Measure(id, link string) (M, error) {
	b.mu.Lock()
	h, api, on := b.hot, CopyM(b.apiInfo), Str(b.status["state"]) == "on"
	b.mu.Unlock()
	if !on || h == nil || Int(api["apiPort"]) == 0 {
		return nil, errors.New("Подробный замер идёт через работающее ядро: сначала подключитесь.")
	}
	way := "direct"
	if id != "direct" {
		if way = h.tags[id]; way == "" {
			return nil, errors.New("Этого сервера в работающем ядре нет: переподключитесь.")
		}
	}
	if link = strings.TrimSpace(link); link == "" {
		link = qualityURL
	} else if !strings.Contains(link, "://") {
		link = "https://" + link
	}
	u, err := url.Parse(link)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("Адрес сайта не разобран.")
	}
	q := url.Values{"way": {way}, "url": {link}, "count": {"5"}, "timeout": {"8000"}}
	req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/uniconnect/measure?%s", Int(api["apiPort"]), q.Encode()), nil)
	req.Header.Set("Authorization", "Bearer "+Str(api["secret"]))
	res, err := (&http.Client{Timeout: 100 * time.Second, Transport: &http.Transport{Proxy: nil}}).Do(req)
	if err != nil {
		return nil, errors.New("Ядро не ответило.")
	}
	defer res.Body.Close()
	var m M
	if err := json.NewDecoder(res.Body).Decode(&m); err != nil {
		return nil, errors.New("Ядро не умеет подробный замер: обновите его.")
	}
	if res.StatusCode != 200 {
		return nil, errors.New("Замер не удался: " + OrS(Str(m["message"]), fmt.Sprint(res.StatusCode)))
	}
	return m, nil
}
