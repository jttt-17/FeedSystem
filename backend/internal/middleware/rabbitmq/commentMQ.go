package rabbitmq

import (
	"context"
	"errors"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	CommentExchange   = "comment.events"
	CommentQueue      = "comment.events"
	CommentBindingKey = "comment.*"

	CommentPublishRK = "comment.publish"
	CommentDeleteRK  = "comment.delete"
)

type CommentEvent struct {
	EventID    string    `json:"event_id"`
	Action     string    `json:"action"`
	CommentID  uint      `json:"comment_id,omitempty"`
	Username   string    `json:"username,omitempty"`  //评论的人
	VideoID    uint      `json:"video_id,omitempty"`  //评论的视频id
	AuthorID   uint      `json:"author_id,omitempty"` //评论的人
	Content    string    `json:"content,omitempty"`
	OccurredAt time.Time `json:"occurred_at"`
}
type CommentMQ struct {
	ch *amqp.Channel
}

// 建立通道，声明交换机、队列、死信队列，及其绑定
func NewCommentMQ(base *RabbitMQ) (*CommentMQ, error) {
	if base == nil {
		return nil, errors.New("rabbitmq base is nil")
	}
	ch, err := base.NewChannel()
	if err != nil {
		return nil, err
	}
	if err := DeclareTopic(ch, CommentExchange, CommentQueue, CommentBindingKey); err != nil {
		ch.Close()
		return nil, err
	}
	return &CommentMQ{ch: ch}, nil
}

func (c *CommentMQ) Publish(ctx context.Context, username string, videoID, authorID uint, content string) error {
	return c.publish(ctx, "publish", CommentPublishRK, CommentEvent{
		Username: username,
		VideoID:  videoID,
		AuthorID: authorID,
		Content:  content,
	})
}

func (c *CommentMQ) Delete(ctx context.Context, commentID uint) error {
	return c.publish(ctx, "delete", CommentDeleteRK, CommentEvent{
		CommentID: commentID,
	})
}

func (c *CommentMQ) publish(ctx context.Context, action, routingKey string, evt CommentEvent) error {
	if c == nil || c.ch == nil {
		return errors.New("comment mq is not initialized")
	}
	id, err := newEventID(16)
	if err != nil {
		return err
	}
	evt.EventID = id
	evt.Action = action
	evt.OccurredAt = time.Now().UTC()
	return PublishJSON(ctx, c.ch, CommentExchange, routingKey, evt)
}
