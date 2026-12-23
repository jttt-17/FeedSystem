// unfollow不会产生notification，删掉unfollow内容
// 剩下follow功能
package rabbitmq

import (
	"context"
	"errors"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type SocialMQ struct {
	ch *amqp.Channel
}

const (
	SocialExchange   = "social.events"
	SocialQueue      = "social.events"
	SocialBindingKey = "social.*"

	SocialFollowRK   = "social.follow"
	SocialUnfollowRK = "social.unfollow"
)

type SocialEvent struct {
	EventID    string    `json:"event_id"`
	Action     string    `json:"action"`
	FollowerID uint      `json:"follower_id"`
	VloggerID  uint      `json:"vlogger_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

// 只声明交换机，供notification使用，不再创建无人消费的 social.events 队列
func NewSocialMQ(base *RabbitMQ) (*SocialMQ, error) {
	if base == nil {
		return nil, errors.New("rabbitmq base is nil")
	}
	ch, err := base.NewChannel()
	if err != nil {
		return nil, err
	}

	if err := DeclareExchange(ch, SocialExchange); err != nil {
		ch.Close()
		return nil, err
	}
	return &SocialMQ{ch: ch}, nil
}

func (s *SocialMQ) Follow(ctx context.Context, followerID, vloggerID uint) error {
	return s.publish(ctx, "follow", SocialFollowRK, followerID, vloggerID)
}

func (s *SocialMQ) publish(ctx context.Context, action, routingKey string, followerID, vloggerID uint) error {
	if s == nil || s.ch == nil {
		return errors.New("social mq is not initialized")
	}
	if followerID == 0 || vloggerID == 0 {
		return errors.New("followerID and vloggerID are required")
	}
	id, err := newEventID(16)
	if err != nil {
		return err
	}
	evt := SocialEvent{
		EventID:    id,
		Action:     action,
		FollowerID: followerID,
		VloggerID:  vloggerID,
		OccurredAt: time.Now().UTC(),
	}
	return PublishJSON(ctx, s.ch, SocialExchange, routingKey, evt)
}

func DeclareExchange(ch *amqp.Channel, exchange string) error {
	if ch == nil {
		return errors.New("channel is not initialized")
	}
	if exchange == "" {
		return errors.New("exchange is required")
	}
	return ch.ExchangeDeclare(
		exchange,
		"topic",
		true,  // durable 持久化
		false, // auto-deleted
		false, // internal
		false, // no-wait
		nil,
	)
}
