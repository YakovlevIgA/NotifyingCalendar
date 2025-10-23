package mailer

import (
	"fmt"
	"net/smtp"
	"os"
	"third/internal/logger"
	"third/internal/models"
)

func SendEventReminderEmail(log *logger.AsyncLogger, event *models.Event, recipientEmail string) error {

	from := os.Getenv("SMTP_FROM")
	pass := os.Getenv("SMTP_PASS")

	subject := "⏰ Напоминание о мероприятии"
	body := fmt.Sprintf(
		"Здравствуйте!\n\nНапоминаем, что мероприятие «%s» начнётся %s.\nНе пропустите!",
		event.Title,
		event.StartTime.Format("02.01.2006 15:04"),
	)

	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\n\r\n%s",
		from, recipientEmail, subject, body,
	)

	smtpServer := "smtp.gmail.com:587"
	auth := smtp.PlainAuth("", from, pass, "smtp.gmail.com")

	if err := smtp.SendMail(smtpServer, auth, from, []string{recipientEmail}, []byte(msg)); err != nil {
		log.Infow("Ошибка при отправке email пользователю %s: %v", recipientEmail, err)
		return fmt.Errorf("send reminder email: %w", err)
	}

	log.Infow(
		"📧 Напоминание о событии успешно отправлено пользователю",
		"email", recipientEmail,
		"event_id", event.ID,
	)
	return nil
}
