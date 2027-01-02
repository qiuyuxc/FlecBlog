package service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"flec_blog/pkg/musicapi"
	"flec_blog/pkg/utils"

	"github.com/tcolgate/mp3"
)

type musicStream struct {
	url      string
	preview  []byte
	revision string
	until    time.Time
}

func (s *MusicAuthorization) clearMusicCache(revision string) {
	s.music.mu.Lock()
	defer s.music.mu.Unlock()
	if s.profileRevision == revision {
		s.profile, s.profileRevision = musicapi.Profile{}, ""
	}
	for key, stream := range s.music.streams {
		if stream.revision == revision {
			delete(s.music.streams, key)
		}
	}
}

// 缓存少量试听片段或即将播放的临时地址，避免播放器每次 Range 都重新请求解析。
func (s *MusicService) rememberStream(key string, stream musicStream) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.streams) >= 12 {
		oldest := ""
		for k, entry := range s.streams {
			if oldest == "" || entry.until.Before(s.streams[oldest].until) {
				oldest = k
			}
		}
		delete(s.streams, oldest)
	}
	s.streams[key] = stream
}

func (s *MusicService) resolveAudio(ctx context.Context, song musicapi.Song, account musicAccount) (musicapi.Audio, error) {
	var audio musicapi.Audio
	var err error
	provider := song.AccountProvider()
	switch {
	case provider == "netease":
		audio, err = s.netease.Audio(ctx, song.ID, account.cookie)
	case provider == "kugou" && account.revision != "":
		audio, err = s.kugou.Audio(ctx, song.KugouHash, account.cookie)
	case provider == "kugou" && song.URL == "":
		return s.kugouPreview(ctx, song)
	default:
		return musicapi.Audio{URL: song.URL, Preview: true}, nil
	}
	if err != nil {
		return musicapi.Audio{}, err
	}
	u, err := utils.ValidateURL(audio.URL)
	if err != nil || u.User != nil || u.Port() != "" {
		return musicapi.Audio{}, musicapi.ErrNoAudio
	}
	host := strings.ToLower(u.Hostname())
	if provider == "kugou" {
		// 部分酷狗音频 CDN 只为上游返回的原协议提供服务。
		if !strings.HasSuffix(host, ".kugou.com") {
			return musicapi.Audio{}, musicapi.ErrNoAudio
		}
	} else {
		if !strings.HasSuffix(host, ".music.126.net") && !strings.HasSuffix(host, ".music.163.com") {
			return musicapi.Audio{}, musicapi.ErrNoAudio
		}
		u.Scheme = "https"
	}
	audio.URL = u.String()
	return audio, nil
}

func (s *MusicService) streamFor(ctx context.Context, key string, song musicapi.Song, account musicAccount) (musicStream, error) {
	cacheKey := account.revision + ":" + key
	s.mu.Lock()
	stream, found := s.streams[cacheKey]
	s.mu.Unlock()
	if found && time.Now().Before(stream.until) {
		return stream, nil
	}
	value, err, _ := s.requests.Do("audio:"+cacheKey, func() (any, error) {
		// 每个平台单独限流，缓存命中和并发的同曲请求共用一次解析。
		if account.revision != "" {
			rate, err := s.playLimit.Get(ctx, song.AccountProvider())
			if err != nil || rate.Reached {
				return nil, musicapi.ErrLimited
			}
		}
		audio, err := s.resolveAudio(ctx, song, account)
		if err != nil {
			return nil, err
		}
		resolved := musicStream{revision: account.revision, until: time.Now().Add(time.Minute)}
		if audio.Preview || account.revision == "" {
			clip, err := s.preview(ctx, audio.URL)
			if err != nil {
				return nil, err
			}
			resolved.preview = clip
		} else {
			resolved.url = audio.URL
		}
		s.rememberStream(cacheKey, resolved)
		return resolved, nil
	})
	if err != nil {
		return musicStream{}, err
	}
	return value.(musicStream), nil
}

const maxPreviewBytes = 4 << 20

func (s *MusicService) preview(ctx context.Context, rawURL string) ([]byte, error) {
	u, err := utils.ValidateURL(rawURL)
	if err != nil {
		return nil, musicapi.ErrUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, musicapi.ErrUnavailable
	}
	// 始终从音源开头取样，浏览器的 Range 仅作用于截取后的片段。
	req.Header.Set("Range", "bytes=0-"+strconv.Itoa(maxPreviewBytes-1))
	res, err := s.media.Do(req)
	if err != nil {
		return nil, musicapi.ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusPartialContent {
		if span := res.Header.Get("Content-Range"); span != "" && !strings.HasPrefix(span, "bytes 0-") {
			return nil, musicapi.ErrNoAudio
		}
	} else if res.StatusCode != http.StatusOK {
		return nil, musicapi.ErrNoAudio
	}
	return mp3Preview(res.Body)
}

// 在服务端按完整音频帧截取，避免可变码率、拖动进度和分段请求延长试听。
func mp3Preview(source io.Reader) ([]byte, error) {
	reader := bufio.NewReader(io.LimitReader(source, maxPreviewBytes))
	if header, err := reader.Peek(10); err == nil && string(header[:3]) == "ID3" {
		size := 0
		for _, b := range header[6:10] {
			size = (size << 7) | int(b&0x7f)
		}
		if _, err := reader.Discard(10 + size); err != nil {
			return nil, musicapi.ErrNoAudio
		}
	}
	decoder := mp3.NewDecoder(reader)
	var frame mp3.Frame
	var clip bytes.Buffer
	var duration time.Duration
	var frames uint32
	var xingOffset int
	for {
		var skipped int
		if err := decoder.Decode(&frame, &skipped); err != nil || frame.Header().Layer() != mp3.Layer3 || skipped > 0 {
			break
		}
		if duration+frame.Duration() > 30*time.Second {
			break
		}
		if clip.Len() == 0 {
			// 保留原有的 VBR 时长标记，清掉整首歌曲的跳转表和帧计数。
			header, _ := io.ReadAll(frame.Reader())
			side, _ := frame.SideInfoLength()
			offset := 4 + side
			if frame.Header().Protection() {
				offset += 2
			}
			if len(header) >= offset+16 && (string(header[offset:offset+4]) == "Xing" || string(header[offset:offset+4]) == "Info") {
				xingOffset = offset
				clear(header[offset+4:])
				clip.Write(header)
				continue
			}
		}
		duration += frame.Duration()
		frames++
		_, _ = clip.ReadFrom(frame.Reader())
	}
	if frames == 0 {
		return nil, musicapi.ErrNoAudio
	}
	if xingOffset > 0 {
		info := clip.Bytes()[xingOffset+4:]
		binary.BigEndian.PutUint32(info, 3) // frames | bytes
		binary.BigEndian.PutUint32(info[4:], frames)
		binary.BigEndian.PutUint32(info[8:], uint32(clip.Len()))
	}
	return clip.Bytes(), nil
}

var audioRange = regexp.MustCompile(`^bytes=(?:[0-9]+-[0-9]*|-[0-9]+)$`)

// ServeAudio 只代理当前歌单和当前授权允许的音源，不把上游签名链接或 Cookie 交给播放器。
func (s *MusicService) ServeAudio(w http.ResponseWriter, r *http.Request, key string) error {
	song, err := s.findSong(r.Context(), key)
	if err != nil {
		return err
	}
	return s.serveSongAudio(w, r, key, song)
}

// 歌单、动态与点歌共用播放限制、实时授权检查、试听裁剪和 Range 处理。
func (s *MusicService) serveSongAudio(w http.ResponseWriter, r *http.Request, key string, song musicapi.Song) error {
	ctx := r.Context()
	var account musicAccount
	var err error
	authorization := s.Authorizations[song.AccountProvider()]
	if authorization != nil {
		account, err = authorization.account(ctx)
		if err != nil {
			return err
		}
	}
	stream, err := s.streamFor(ctx, key, song, account)
	if errors.Is(err, musicapi.ErrExpired) && account.revision != "" {
		if err := authorization.expireGrant(ctx, account.revision); err != nil {
			return err
		}
		stream, err = s.streamFor(ctx, key, song, musicAccount{})
	}
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if stream.preview != nil {
		w.Header().Set("Content-Type", "audio/mpeg")
		http.ServeContent(w, r, "preview.mp3", time.Time{}, bytes.NewReader(stream.preview))
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, stream.url, nil)
	if err != nil {
		return musicapi.ErrNoAudio
	}
	if span := r.Header.Get("Range"); span != "" {
		if !audioRange.MatchString(span) {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return nil
		}
		req.Header.Set("Range", span)
	}
	res, err := s.streaming.Do(req)
	if err != nil {
		return musicapi.ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusPartialContent {
		return musicapi.ErrNoAudio
	}
	// 在解析或连接 CDN 期间也可能收到撤销请求。
	var current int64
	if err := authorization.grants(ctx).Where("connected AND revision = ?", stream.revision).Count(&current).Error; err != nil {
		return err
	}
	if current == 0 {
		res.Body.Close()
		authorization.clearMusicCache(stream.revision)
		preview, err := s.streamFor(ctx, key, song, musicAccount{})
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		http.ServeContent(w, r, "preview.mp3", time.Time{}, bytes.NewReader(preview.preview))
		return nil
	}
	for _, key := range []string{"Accept-Ranges", "Content-Length", "Content-Range"} {
		if value := res.Header.Get(key); value != "" {
			w.Header().Set(key, value)
		}
	}
	w.Header().Set("Content-Type", "audio/mpeg")
	w.WriteHeader(res.StatusCode)
	_, _ = io.Copy(w, res.Body)
	return nil
}
