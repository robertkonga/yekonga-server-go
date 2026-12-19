package yekonga

import (
	"fmt"

	"github.com/robertkonga/yekonga-server-go/v3/config"
	"github.com/robertkonga/yekonga-server-go/v3/datatype"
	"github.com/robertkonga/yekonga-server-go/v3/gateway"
	"github.com/robertkonga/yekonga-server-go/v3/gateway/payment"
	"github.com/robertkonga/yekonga-server-go/v3/gateway/setting"
	"github.com/robertkonga/yekonga-server-go/v3/helper"
	"github.com/robertkonga/yekonga-server-go/v3/helper/console"
	"github.com/robertkonga/yekonga-server-go/v3/helper/logger"
)

// AddCloudFunction registers a new cloud function
func (y *YekongaData) SetSendSMS(fn BackendCloudFunction) error {
	y.mut.Lock()
	defer y.mut.Unlock()

	if _, exists := y.primaryFunctions[SendSMSCloudFunctionKey]; exists {
		return fmt.Errorf("cloud function %s already exists", SendSMSCloudFunctionKey)
	}

	y.primaryFunctions[SendSMSCloudFunctionKey] = fn
	logger.Error("Registered cloud function", SendSMSCloudFunctionKey)
	return nil
}

func (y *YekongaData) SendSMS(data setting.SendParams, config *config.SMSGatewayConfig) (*setting.SendResponse, error) {
	y.mut.RLock()
	fun, exists := y.primaryFunctions[SendSMSCloudFunctionKey]
	y.mut.RUnlock()

	if exists {
		result, err := fun(data)

		if r, ok := result.(*setting.SendResponse); ok {
			return r, err
		}

		return nil, err
	}

	provider := gateway.NewSMSProvider(&y.Config.ApiGateway.SMS)
	result, err := provider.Send(data, config)

	return result, err
}

// AddCloudFunction registers a new cloud function
func (y *YekongaData) SetSendEmail(fn BackendCloudFunction) error {
	y.mut.Lock()
	defer y.mut.Unlock()

	if _, exists := y.primaryFunctions[SendEmailCloudFunctionKey]; exists {
		return fmt.Errorf("cloud function %s already exists", SendEmailCloudFunctionKey)
	}

	y.primaryFunctions[SendEmailCloudFunctionKey] = fn
	logger.Error("Registered cloud function", SendEmailCloudFunctionKey)
	return nil
}

func (y *YekongaData) SendEmail(data helper.EmailMessage, config *config.SMTPConfig) (*setting.SendResponse, error) {
	y.mut.RLock()
	fun, exists := y.primaryFunctions[SendSMSCloudFunctionKey]
	y.mut.RUnlock()

	if exists {
		result, err := fun(data)

		if r, ok := result.(*setting.SendResponse); ok {
			return r, err
		}

		return nil, err
	}

	// Initialize with your config
	sender := helper.NewEmailSender(&y.Config.Mail.SMTP)

	// Example 4: Send complex email with all features
	err := sender.Send(&data, config)

	var result *setting.SendResponse

	if err != nil {
		console.Error("Error sending complex email: %v\n", err)
	} else {
		result = &setting.SendResponse{
			Status:  "SUCCESS",
			Message: "Complex email sent successfully!",
		}
		fmt.Println("Complex email sent successfully!")
	}

	return result, err
}

// AddCloudFunction registers a new cloud function
func (y *YekongaData) SetSendWhatsapp(fn BackendCloudFunction) error {
	y.mut.Lock()
	defer y.mut.Unlock()

	if _, exists := y.primaryFunctions[SendWhatsappCloudFunctionKey]; exists {
		return fmt.Errorf("cloud function %s already exists", SendWhatsappCloudFunctionKey)
	}

	y.primaryFunctions[SendWhatsappCloudFunctionKey] = fn
	logger.Error("Registered cloud function", SendWhatsappCloudFunctionKey)
	return nil
}

func (y *YekongaData) SendWhatsapp(data setting.SendParams, config *config.WhatsappGatewayConfig) (*setting.SendResponse, error) {
	y.mut.RLock()
	fun, exists := y.primaryFunctions[SendWhatsappCloudFunctionKey]
	y.mut.RUnlock()

	if exists {
		result, err := fun(data)

		if r, ok := result.(*setting.SendResponse); ok {
			return r, err
		}

		return nil, err
	}

	provider := gateway.NewWhatsappProvider(&y.Config.ApiGateway.Whatsapp)
	result, err := provider.Send(data, config)

	return result, err
}

// WhatsappTemplates returns the template API (list, get, create, update,
// delete) of the configured WhatsApp provider ("meta" or "infobip"). Templates
// use the same Meta-style shape for both providers.
func (y *YekongaData) WhatsappTemplates() (setting.WhatsappTemplateManager, error) {
	return gateway.NewWhatsappTemplateManager(&y.Config.ApiGateway.Whatsapp)
}

// PaymentWebhookData is what a SetPaymentWebhook function receives.
type PaymentWebhookData struct {
	Event   *payment.WebhookEvent // authenticated notification; Event.Success reports a settled payment
	Payment *datatype.DataMap     // Payment record after the webhook was applied; nil when none matches or the event carries no payment state
	Request *Request
}

// SetPaymentWebhook registers a function that runs for every authenticated
// payment webhook, after the Payment record has been updated. It receives a
// *PaymentWebhookData. Returning an error answers the gateway with 500 so it
// retries; the retry calls the function again, so it must be idempotent.
func (y *YekongaData) SetPaymentWebhook(fn BackendCloudFunction) error {
	y.mut.Lock()
	defer y.mut.Unlock()

	if _, exists := y.primaryFunctions[PaymentCloudFunctionKey]; exists {
		return fmt.Errorf("cloud function %s already exists", PaymentCloudFunctionKey)
	}

	y.primaryFunctions[PaymentCloudFunctionKey] = fn
	logger.Error("Registered cloud function", PaymentCloudFunctionKey)
	return nil
}

// PaymentWebhook runs the function registered with SetPaymentWebhook, if any.
func (y *YekongaData) PaymentWebhook(data *PaymentWebhookData) error {
	y.mut.RLock()
	fun, exists := y.primaryFunctions[PaymentCloudFunctionKey]
	y.mut.RUnlock()

	if !exists {
		return nil
	}

	_, err := fun(data)

	return err
}

func (y *YekongaData) ManualPaymentWebhook(req *Request, input payment.PaymentRequest) error {
	input.Status = string(payment.StatusSucceeded)

	paymentData, response, err := y.CreatePayment(req, "manual", input)

	if err != nil {
		return err
	}

	// (*paymentData)["status"] = payment.StatusSucceeded
	// (*paymentData)["isPaid"] = true
	// (*paymentData)["paidAt"] = helper.GetTimestamp(nil)

	webhookData := PaymentWebhookData{
		Event: &payment.WebhookEvent{
			Provider: "manual",
			Type:     "createPayment",
			Success:  true,
			Result: &payment.PaymentResult{
				Provider:          "manual",
				Reference:         input.Reference,
				ProviderRef:       input.Reference,        // gateway order/checkout id
				ProviderPaymentID: helper.GetHexString(8), // id needed to refund (capture id, transaction id, confirmation code)
				Status:            payment.StatusSucceeded,
				Amount:            input.Amount,
				Currency:          input.Currency,
				Method:            input.Method, // channel / payment method as reported by the gateway
				Raw:               response.Raw,
			},
		},
		Payment: paymentData,
		Request: req,
	}

	return y.PaymentWebhook(&webhookData)
}
