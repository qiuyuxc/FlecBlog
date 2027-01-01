package service

import (
	"bytes"
	"errors"
	"testing"

	"flec_blog/pkg/netease"
)

func TestMusicChartReplacesPersonalPlaylist(t *testing.T) {
	config := map[string]any{"music_server": "netease_top", "music_chart": "rising", "music_id": "99887766"}
	publicMusicConfig(config)
	if config["music_server"] != "netease" || config["music_id"] != "19723756" || config["music_chart"] != nil {
		t.Fatal("榜单模式只能返回榜单 ID")
	}
	if playlistID("netease_top", "", "99887766") != "3778678" || playlistID("tencent", "hot", "99887766") != "" {
		t.Fatal("默认榜单或 QQ 音乐平台解析错误")
	}
}

func TestMP3PreviewLimitsDurationAcrossBitrates(t *testing.T) {
	// MPEG-1 Layer III，48 kHz，每帧 1152 个采样。交替使用 128 kbps 和 192 kbps。
	var audio bytes.Buffer
	audio.WriteString("ID3\x04\x00\x00\x00\x00\x00\x04test")
	for range 750 {
		for _, rate := range []struct {
			header byte
			bytes  int
		}{{0x94, 384}, {0xb4, 576}} {
			audio.Write([]byte{0xff, 0xfb, rate.header, 0})
			audio.Write(make([]byte, rate.bytes-4))
		}
	}
	preview, err := mp3Preview(&audio)
	if err != nil || len(preview) != (384+576)*625 {
		t.Fatalf("试听应恰好包含 1250 帧，实际字节数 %d，错误 %v", len(preview), err)
	}
	if _, err = mp3Preview(bytes.NewBufferString("audio unavailable")); !errors.Is(err, netease.ErrNoAudio) {
		t.Fatal("不可解析的音频应停止播放")
	}
}
