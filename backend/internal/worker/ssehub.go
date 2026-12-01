// 把通知推送给客户
// 业务流程：
// A给B点赞->点赞通知通过交换机转发到相应队列（notificationworker.go监听这个队列）
// ->notificationworker.go判断通知类型，然后调用hub.push（ssehub.go）
// ->由ssehub根据通知的接收者发送到对应的用户->用户接收到消息
package worker

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jttt-17/feedsystem/backend/internal/auth"
	"gorm.io/gorm"
)

type SSEHub struct {
	mu      sync.RWMutex
	clients map[uint][]chan *Notification //用户ID → 该用户所有在线连接的通知通道
	db      *gorm.DB
}

func NewSSEHub(db *gorm.DB) *SSEHub {
	return &SSEHub{
		clients: make(map[uint][]chan *Notification),
		db:      db,
	}
}

// userID为接收方（被点赞、评论、关注），n为通知消息
// 推送notification给接收方
func (h *SSEHub) Push(userID uint, n *Notification) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	chs, ok := h.clients[userID]
	if !ok {
		return
	}
	for _, ch := range chs {
		select {
		case ch <- n: //ch 是一个有缓冲 Channel,如果 Channel 已满，新通知就被丢弃了。
		default:
		}
	}
}

// 用户建立 SSE 连接
func (h *SSEHub) Subscribe(userID uint) chan *Notification {
	//一条channel最多装20条消息
	ch := make(chan *Notification, 20)
	h.mu.Lock()
	h.clients[userID] = append(h.clients[userID], ch)
	h.mu.Unlock()
	return ch

}

// 用户断掉一个连接
func (h *SSEHub) Unsubscribe(userID uint, ch chan *Notification) {
	h.mu.Lock()
	defer h.mu.Unlock()

	chs := h.clients[userID]

	for i, c := range chs {
		if c == ch {
			//删除第i个，切片为左闭右开
			chs = append(chs[:i], chs[i+1:]...)

			if len(chs) == 0 {
				delete(h.clients, userID)
			} else {
				h.clients[userID] = chs
			}

			//关闭用户断掉的channel
			close(c)
			return
		}
	}
}

// 从上下文中获取登录用户的id，上线了则可以subscribe
func sseAccountID(c *gin.Context) (uint, bool) {
	accountID, ok := c.Get("accountID")
	if !ok {
		return 0, false
	}
	userID, ok := accountID.(uint)
	return userID, ok && userID != 0
}

// JWT认证
func (h *SSEHub) SSERequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		//从url获取token
		token := c.Query("token")

		//url中没有,从请求头中获取
		if token == "" {
			token = c.GetHeader("Authorization")
			if len(token) > 7 && token[:7] == "Bearer " {
				token = token[7:]
			}
		}
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing token"})
			return
		}
		claims, err := auth.ParseToken(token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}

		//后面的 Handler 就可以通过c.Get("accountID")获取当前登录用户的 ID，不用再解析token
		c.Set("accountID", claims.AccountID)
		c.Next()
	}
}

// 建立真正的 SSE 长连接，监听用户的channel，有消息则发给接收方
func (h *SSEHub) SSEHandler(c *gin.Context) {
	userID, ok := sseAccountID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid account"})
		return
	}

	c.Writer.Header().Set("Content-Type", "text/event-stream") //告诉浏览器这是sse数据流
	c.Writer.Header().Set("Cache-Control", "no-cache")         //禁止缓存
	c.Writer.Header().Set("Connection", "keep-alive")          //保持连接
	c.Writer.WriteHeader(http.StatusOK)

	ch := h.Subscribe(userID)
	defer h.Unsubscribe(userID, ch)

	ctx := c.Request.Context()
	flusher, _ := c.Writer.(http.Flusher)

	for {
		select {
		case <-ctx.Done():
			return
		case n, ok := <-ch:
			if !ok {
				return
			}
			b, _ := json.Marshal(n)
			fmt.Fprintf(c.Writer, "data: %s\n\n", b)
			if flusher != nil {
				//实时发送
				flusher.Flush()
			}
		case <-time.After(30 * time.Second):
			fmt.Fprintf(c.Writer, ": keepalive\n\n")
			if flusher != nil {
				flusher.Flush()
			}
		}
	}
}

// 查询最新的50条历史消息
func (h *SSEHub) ListHandler(c *gin.Context) {
	userID, ok := sseAccountID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid account"})
		return
	}

	var notifications []Notification

	if err := h.db.WithContext(c.Request.Context()).Where("recipient_id=?", userID).Order("created_at desc").Limit(50).Find(&notifications).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	if notifications == nil {
		notifications = []Notification{}
	}
	c.JSON(200, gin.H{"notifications": notifications})
}

// 标记通知为已读
func (h *SSEHub) MarkReadHandler(c *gin.Context) {
	userID, ok := sseAccountID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid account"})
		return
	}

	var req struct {
		ID *uint `json:"id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var err error
	if req.ID != nil {
		//标记一条消息为已读
		err = h.db.WithContext(c.Request.Context()).Model(&Notification{}).Where("id=? AND recipient_id=?", *req.ID, userID).Update("is_read", true).Error
	} else {
		//把全部消息标记为已读
		err = h.db.WithContext(c.Request.Context()).Model(&Notification{}).Where("recipient_id = ?", userID).Update("is_read", true).Error
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"message": "ok"})
}

// 查询某个用户的未读消息数
func (h *SSEHub) UnreadCountHandler(c *gin.Context) {
	userID, ok := sseAccountID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid account"})
		return
	}

	var count int64

	if err := h.db.WithContext(c.Request.Context()).Model(&Notification{}).Where("recipient_id=? AND is_read=?", userID, false).Count(&count).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"count": count,
	})
}

func (h *SSEHub) RegisterRouters(r *gin.Engine, group *gin.RouterGroup) {
	group.POST("/stream", h.SSEHandler)        //建立sse流
	group.POST("/list", h.ListHandler)         //查询历史消息
	group.POST("/markRead", h.MarkReadHandler) //标记1条或者全部消息已读
	group.POST("/unreadCount", h.UnreadCountHandler)
}
