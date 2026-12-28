package httpapi

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/superard/anducore-dmc/apps/portal-api/internal/billing"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

// Templates transacionais de e-mail em pt-BR e en. O idioma segue a
// preferência persistida da conta (preferred_language); contas antigas ou
// sem preferência recebem pt-BR — idioma juridicamente prevalente.

func accountLanguage(account store.Account) string {
	if account.PreferredLanguage == "en" {
		return "en"
	}
	return "pt-BR"
}

// mailCycleLabel traduz o rótulo de ciclo de cobrança nos e-mails — o
// billing.BillingCycleLabel fixo em pt-BR não serve para mensagens em inglês.
func mailCycleLabel(cycle, lang string) string {
	if lang == "en" {
		if cycle == billing.CycleAnnual {
			return "annual"
		}
		return "monthly"
	}
	return billing.BillingCycleLabel(cycle)
}

func mailEmailVerification(account store.Account, link string) (string, string) {
	if accountLanguage(account) == "en" {
		return "Confirm your e-mail — Anducore DMC",
			"Hello, " + account.DisplayName + ".\n\nConfirm the e-mail for your Anducore DMC account by opening this link:\n\n" + link + "\n\nThe link expires in 24 hours. If you did not create this account, ignore this e-mail."
	}
	return "Confirme seu e-mail — Anducore DMC",
		"Olá, " + account.DisplayName + ".\n\nConfirme o e-mail da sua conta Anducore DMC abrindo este link:\n\n" + link + "\n\nO link expira em 24 horas. Se você não criou esta conta, ignore este e-mail."
}

func mailPasswordReset(account store.Account, link string) (string, string) {
	if accountLanguage(account) == "en" {
		return "Password recovery — Anducore DMC",
			"Hello, " + account.DisplayName + ".\n\nWe received a password recovery request for your Anducore DMC account. Open this link to set a new password:\n\n" + link + "\n\nThe link expires in 30 minutes and can only be used once. If you did not request recovery, ignore this e-mail."
	}
	return "Recuperação de senha — Anducore DMC",
		"Olá, " + account.DisplayName + ".\n\nRecebemos uma solicitação de recuperação de senha da sua conta Anducore DMC. Abra este link para definir uma nova senha:\n\n" + link + "\n\nO link expira em 30 minutos e só pode ser usado uma vez. Se você não solicitou a recuperação, ignore este e-mail."
}

func mailSubscriptionCancelRequested(account store.Account, subscriptionID string) (string, string) {
	if accountLanguage(account) == "en" {
		return "Subscription cancellation — Anducore DMC",
			"Hello, " + account.DisplayName + ".\n\nCancellation of renewal for subscription " + subscriptionID + " has been requested. The contracted capacity remains available until the end of the already paid period.\n\nIf you do not recognize this operation, open the portal and review your account immediately."
	}
	return "Cancelamento de assinatura — Anducore DMC",
		"Olá, " + account.DisplayName + ".\n\nO cancelamento da renovação da assinatura " + subscriptionID + " foi solicitado. A capacidade contratada permanecerá disponível até o fim do período já pago.\n\nSe você não reconhece esta operação, acesse o portal e revise sua conta imediatamente."
}

func mailBillingSubscriptionEvent(account store.Account, eventType, productName, cycleLabel, installationName, portalURL string, capacity int64) (string, string, bool) {
	lang := accountLanguage(account)
	if lang == "en" {
		switch eventType {
		case "subscription.created", "subscription.activated", "subscription.trialing":
			return "Subscription activated — Anducore DMC",
				"Hello, " + account.DisplayName + ".\n\nThe subscription " + productName + " (" + cycleLabel + ") has been activated for installation \"" + installationName + "\". It adds " + strconv.FormatInt(capacity, 10) + " devices to the commercial capacity while active.\n\nThe self-hosted server will reflect the new capacity on the next license renewal. You can follow the status at: " + portalURL + "\n\nThe fiscal receipt for the charge is issued by Paddle separately.", true
		case "subscription.past_due":
			return "Subscription payment failed — Anducore DMC",
				"Hello, " + account.DisplayName + ".\n\nWe could not charge the renewal of subscription " + productName + " (" + cycleLabel + ") for installation \"" + installationName + "\".\n\nThe contracted capacity remains counted during the initial grace period of up to seven days, per the commercial policy, while Paddle performs retries. Update the payment method via the link sent by Paddle or follow the subscription at: " + portalURL + "\n\nAfter the grace period ends without regularization, paid capacity may stop being included in the next license tokens. Your server's data and devices are not deleted by this reduction.", true
		case "subscription.canceled":
			return "Subscription ended — Anducore DMC",
				"Hello, " + account.DisplayName + ".\n\nThe subscription " + productName + " (" + cycleLabel + ") for installation \"" + installationName + "\" has ended. The corresponding paid capacity will no longer be included in the next license tokens renewed by the server.\n\nYou can subscribe again whenever needed at: " + portalURL, true
		default:
			return "", "", false
		}
	}
	switch eventType {
	case "subscription.created", "subscription.activated", "subscription.trialing":
		return "Assinatura ativada — Anducore DMC",
			"Olá, " + account.DisplayName + ".\n\nA assinatura " + productName + " (" + cycleLabel + ") foi ativada para a instalação \"" + installationName + "\". Ela adiciona " + strconv.FormatInt(capacity, 10) + " dispositivos à capacidade comercial enquanto estiver ativa.\n\nO servidor self-hosted refletirá a nova capacidade na próxima renovação de licença. Você pode acompanhar o estado em: " + portalURL + "\n\nO recibo fiscal da cobrança é emitido pelo Paddle separadamente.", true
	case "subscription.past_due":
		return "Falha no pagamento da assinatura — Anducore DMC",
			"Olá, " + account.DisplayName + ".\n\nNão foi possível cobrar a renovação da assinatura " + productName + " (" + cycleLabel + ") da instalação \"" + installationName + "\".\n\nA capacidade contratada permanece considerada durante a tolerância inicial de até sete dias, conforme a política comercial, enquanto o Paddle realiza as retentativas. Atualize o método de pagamento pelo link enviado pelo Paddle ou acompanhe a assinatura em: " + portalURL + "\n\nApós o fim da tolerância sem regularização, a capacidade paga poderá deixar de entrar nos próximos tokens de licença. Os dados e dispositivos do servidor não são apagados por essa redução.", true
	case "subscription.canceled":
		return "Assinatura encerrada — Anducore DMC",
			"Olá, " + account.DisplayName + ".\n\nA assinatura " + productName + " (" + cycleLabel + ") da instalação \"" + installationName + "\" foi encerrada. A capacidade paga correspondente deixará de ser incluída nos próximos tokens de licença renovados pelo servidor.\n\nVocê pode contratar novamente quando necessário em: " + portalURL, true
	default:
		return "", "", false
	}
}

func mailSubscriptionReplacedByUnlimited(account store.Account, productName, cycleLabel, installationName, portalURL string) (string, string) {
	if accountLanguage(account) == "en" {
		return "Subscription replaced by the Unlimited plan — Anducore DMC",
			"Hello, " + account.DisplayName + ".\n\nBecause the Unlimited subscription was activated for installation \"" + installationName + "\", the subscription " + productName + " (" + cycleLabel + ") for the same installation has been scheduled for cancellation at the end of the already paid period, as announced before purchase. There will be no further charges for that subscription after the current period.\n\nThe installation capacity becomes unlimited and no longer depends on the previous packs. You can follow the status at: " + portalURL
	}
	return "Assinatura substituída pelo plano Ilimitado — Anducore DMC",
		"Olá, " + account.DisplayName + ".\n\nComo a assinatura Ilimitado foi ativada para a instalação \"" + installationName + "\", a assinatura " + productName + " (" + cycleLabel + ") da mesma instalação foi agendada para cancelamento ao fim do período já pago, conforme o aviso apresentado antes da compra. Não haverá novas cobranças dessa assinatura após o período vigente.\n\nA capacidade da instalação passa a ser ilimitada e não depende mais dos pacotes anteriores. Você pode acompanhar o estado em: " + portalURL
}

// mailSubscriptionChanged notifica a alteração da assinatura: applied=true
// para upgrade cobrado imediatamente com proration; applied=false para
// downgrade/redução agendada para o fim do ciclo já pago.
func mailSubscriptionChanged(account store.Account, productName, cycleLabel, installationName, portalURL string, applied bool) (string, string) {
	if accountLanguage(account) == "en" {
		if applied {
			return "Subscription changed — Anducore DMC",
				"Hello, " + account.DisplayName + ".\n\nThe subscription for installation \"" + installationName + "\" was changed to " + productName + " (" + cycleLabel + "). The prorated amount was charged immediately per the commercial policy, and the new capacity enters the next license tokens.\n\nYou can follow the subscription at: " + portalURL
		}
		return "Subscription change scheduled — Anducore DMC",
			"Hello, " + account.DisplayName + ".\n\nThe subscription for installation \"" + installationName + "\" will be changed to " + productName + " (" + cycleLabel + ") at the end of the already paid period. Until then, the current configuration and capacity remain unchanged, and no partial refund is issued.\n\nYou can review or undo the scheduled change at: " + portalURL
	}
	if applied {
		return "Assinatura alterada — Anducore DMC",
			"Olá, " + account.DisplayName + ".\n\nA assinatura da instalação \"" + installationName + "\" foi alterada para " + productName + " (" + cycleLabel + "). O valor proporcional foi cobrado imediatamente conforme a política comercial, e a nova capacidade entra nos próximos tokens de licença.\n\nVocê pode acompanhar a assinatura em: " + portalURL
	}
	return "Alteração de assinatura agendada — Anducore DMC",
		"Olá, " + account.DisplayName + ".\n\nA assinatura da instalação \"" + installationName + "\" será alterada para " + productName + " (" + cycleLabel + ") ao fim do período já pago. Até lá, a configuração e a capacidade atuais permanecem inalteradas, e não há reembolso proporcional.\n\nVocê pode revisar ou desfazer a mudança agendada em: " + portalURL
}

// mailDunningReminder envia os lembretes da cadência de inadimplência:
// stage 1 = +3 dias, stage 2 = +7 dias (fim da tolerância).
func mailDunningReminder(account store.Account, productName, cycleLabel, installationName, portalURL string, stage int) (string, string) {
	if accountLanguage(account) == "en" {
		if stage == 2 {
			return "Final notice: subscription suspended — Anducore DMC",
				"Hello, " + account.DisplayName + ".\n\nThis is the final reminder about the failed payment for subscription " + productName + " (" + cycleLabel + ") on installation \"" + installationName + "\".\n\nThe seven-day grace period has ended. The paid capacity may stop being included in the next license tokens until the charge is regularized. Update the payment method via the link sent by Paddle or open: " + portalURL + "\n\nYour server's data and devices are not deleted by this suspension."
		}
		return "Payment reminder — Anducore DMC",
			"Hello, " + account.DisplayName + ".\n\nWe still could not charge the renewal of subscription " + productName + " (" + cycleLabel + ") on installation \"" + installationName + "\". Paddle keeps retrying automatically.\n\nUpdate the payment method via the link sent by Paddle or open: " + portalURL + "\n\nThe contracted capacity remains counted during the grace period of up to seven days."
	}
	if stage == 2 {
		return "Aviso final: assinatura em suspensão — Anducore DMC",
			"Olá, " + account.DisplayName + ".\n\nEste é o último aviso sobre a falha de pagamento da assinatura " + productName + " (" + cycleLabel + ") da instalação \"" + installationName + "\".\n\nA tolerância de sete dias terminou. A capacidade paga poderá deixar de entrar nos próximos tokens de licença até a regularização da cobrança. Atualize o método de pagamento pelo link enviado pelo Paddle ou acesse: " + portalURL + "\n\nOs dados e dispositivos do servidor não são apagados por essa suspensão."
	}
	return "Lembrete de pagamento — Anducore DMC",
		"Olá, " + account.DisplayName + ".\n\nAinda não foi possível cobrar a renovação da assinatura " + productName + " (" + cycleLabel + ") da instalação \"" + installationName + "\". O Paddle continua retentando automaticamente.\n\nAtualize o método de pagamento pelo link enviado pelo Paddle ou acesse: " + portalURL + "\n\nA capacidade contratada permanece considerada durante a tolerância de até sete dias."
}

// mailAccountDeletionRequested confirma o pedido de encerramento: dados
// pessoais anonimizados imediatamente, dados fiscais retidos por um ano.
func mailAccountDeletionRequested(account store.Account, retentionDate string) (string, string) {
	if accountLanguage(account) == "en" {
		return "Account closure confirmed — Anducore DMC",
			"Hello, " + account.DisplayName + ".\n\nThe closure of your Anducore DMC commercial account has been confirmed. Your personal data was anonymized immediately and all sessions were revoked.\n\nActive subscriptions were scheduled for cancellation at the end of the paid period — there will be no further charges. Fiscal and billing records legally required are retained until " + retentionDate + " and then permanently deleted.\n\nThis action is irreversible. If you did not request it, contact support@anducore.com immediately."
	}
	return "Encerramento de conta confirmado — Anducore DMC",
		"Olá, " + account.DisplayName + ".\n\nO encerramento da sua conta comercial Anducore DMC foi confirmado. Seus dados pessoais foram anonimizados imediatamente e todas as sessões foram revogadas.\n\nAs assinaturas ativas foram agendadas para cancelamento ao fim do período pago — não haverá novas cobranças. Os registros fiscais e de cobrança legalmente exigidos ficam retidos até " + retentionDate + " e depois são removidos definitivamente.\n\nEsta ação é irreversível. Se você não a solicitou, contate support@anducore.com imediatamente."
}

// mailTicketCreated confirma a abertura do chamado ao cliente autenticado,
// com número público e link para acompanhamento no portal.
func mailTicketCreated(account store.Account, ticket store.SupportTicket, portalURL string) (string, string) {
	number := "#" + fmt.Sprintf("%d", ticket.PublicNumber)
	if accountLanguage(account) == "en" {
		return "Support ticket " + number + " opened — Anducore DMC",
			"Hello, " + account.DisplayName + ".\n\nYour support request has been registered as ticket " + number + ":\n\n" + ticket.Subject + "\n\nYou can follow the conversation and reply at: " + portalURL + "\n\nWe will also notify you by e-mail when the team responds.\n\n— Anducore Support"
	}
	return "Ticket de suporte " + number + " aberto — Anducore DMC",
		"Olá, " + account.DisplayName + ".\n\nSua solicitação de suporte foi registrada como o ticket " + number + ":\n\n" + ticket.Subject + "\n\nVocê pode acompanhar a conversa e responder em: " + portalURL + "\n\nTambém avisaremos por e-mail quando a equipe responder.\n\n— Suporte Anducore"
}

// mailTicketCreatedContact confirma a abertura do chamado ao visitante sem
// conta: o acompanhamento segue por e-mail — não há link do portal.
func mailTicketCreatedContact(contactEmail string, ticket store.SupportTicket) (string, string) {
	number := "#" + fmt.Sprintf("%d", ticket.PublicNumber)
	lang := "pt-BR"
	if ticket.Locale.Valid && strings.HasPrefix(ticket.Locale.String, "en") {
		lang = "en"
	}
	if lang == "en" {
		return "Support ticket " + number + " received — Anducore DMC",
			"Hello.\n\nYour support request has been registered as ticket " + number + ":\n\n" + ticket.Subject + "\n\nSince you are not signed in to a commercial account, our replies will be sent to this e-mail address (" + contactEmail + "). Keep this number for reference.\n\n— Anducore Support"
	}
	return "Ticket de suporte " + number + " recebido — Anducore DMC",
		"Olá.\n\nSua solicitação de suporte foi registrada como o ticket " + number + ":\n\n" + ticket.Subject + "\n\nComo você não está autenticado em uma conta comercial, nossas respostas serão enviadas para este e-mail (" + contactEmail + "). Guarde este número para referência.\n\n— Suporte Anducore"
}

// mailTicketReply notifica o cliente de uma nova resposta pública da equipe.
func mailTicketReply(recipient, lang string, ticket store.SupportTicket, reply, portalURL string) (string, string) {
	number := "#" + fmt.Sprintf("%d", ticket.PublicNumber)
	if lang == "en" {
		body := "Hello.\n\nThe Anducore support team replied to your ticket " + number + " (" + ticket.Subject + "):\n\n" + reply + "\n"
		if portalURL != "" {
			body += "\nFollow the full conversation at: " + portalURL + "\n"
		} else {
			body += "\nTo reply, write to support@anducore.com mentioning ticket " + number + ".\n"
		}
		return "New reply on ticket " + number + " — Anducore DMC", body + "\n— Anducore Support"
	}
	body := "Olá.\n\nA equipe de suporte Anducore respondeu ao seu ticket " + number + " (" + ticket.Subject + "):\n\n" + reply + "\n"
	if portalURL != "" {
		body += "\nAcompanhe a conversa completa em: " + portalURL + "\n"
	} else {
		body += "\nPara responder, escreva para support@anducore.com mencionando o ticket " + number + ".\n"
	}
	return "Nova resposta no ticket " + number + " — Anducore DMC", body + "\n— Suporte Anducore"
}

// mailTicketStatusChanged avisa o cliente quando o chamado é marcado como
// resolvido ou encerrado pela equipe sem mensagem associada.
func mailTicketStatusChanged(recipient, lang string, ticket store.SupportTicket, portalURL string) (string, string) {
	number := "#" + fmt.Sprintf("%d", ticket.PublicNumber)
	resolved := ticket.Status == store.TicketStatusResolved
	if lang == "en" {
		state := "closed"
		if resolved {
			state = "marked as resolved"
		}
		body := "Hello.\n\nYour support ticket " + number + " (" + ticket.Subject + ") was " + state + " by the Anducore team.\n"
		if resolved {
			body += "\nIf the issue persists, reply in the portal to reopen the ticket. Without a reply, it will be closed automatically after a few days.\n"
		}
		if portalURL != "" {
			body += "\nDetails: " + portalURL + "\n"
		} else {
			body += "\nIf you need to continue, write to support@anducore.com mentioning ticket " + number + ".\n"
		}
		return "Ticket " + number + " " + state + " — Anducore DMC", body + "\n— Anducore Support"
	}
	state := "encerrado"
	if resolved {
		state = "marcado como resolvido"
	}
	body := "Olá.\n\nSeu ticket de suporte " + number + " (" + ticket.Subject + ") foi " + state + " pela equipe Anducore.\n"
	if resolved {
		body += "\nSe o problema persistir, responda no portal para reabrir o ticket. Sem retorno, ele será encerrado automaticamente após alguns dias.\n"
	}
	if portalURL != "" {
		body += "\nDetalhes: " + portalURL + "\n"
	} else {
		body += "\nSe precisar continuar, escreva para support@anducore.com mencionando o ticket " + number + ".\n"
	}
	return "Ticket " + number + " " + state + " — Anducore DMC", body + "\n— Suporte Anducore"
}

func mailInstallationAction(account store.Account, installation store.Installation, action, reason string) (string, string) {
	if accountLanguage(account) == "en" {
		actionEN := action
		switch action {
		case "revogada":
			actionEN = "revoked"
		case "migrada":
			actionEN = "migrated"
		}
		return "Installation change — Anducore DMC",
			"Hello, " + account.DisplayName + ".\n\nThe installation \"" + installation.Name + "\" (" + installation.ID + ") was " + actionEN + " on the Anducore DMC portal.\n\nReason provided: " + reason + "\n\nIf you do not recognize this operation, open the portal, change your password and review the account immediately."
	}
	return "Alteração em instalação — Anducore DMC",
		"Olá, " + account.DisplayName + ".\n\nA instalação \"" + installation.Name + "\" (" + installation.ID + ") foi " + action + " no portal Anducore DMC.\n\nMotivo informado: " + reason + "\n\nSe você não reconhece esta operação, acesse o portal, altere sua senha e revise a conta imediatamente."
}

func mailPromoRedemption(account store.Account, installation store.Installation, redemption store.PromoRedemption) (string, string) {
	expires := time.UnixMilli(redemption.ExpiresAt).UTC().Format("2006-01-02 15:04 UTC")
	benefit := promoProductLabel(redemption.ProductCode)
	capacityText := fmt.Sprintf("%d dispositivos", redemption.Capacity)
	if redemption.ProductCode == billing.ProductUnlimited {
		capacityText = "ilimitada"
	}
	if accountLanguage(account) == "en" {
		capacityText = fmt.Sprintf("%d devices", redemption.Capacity)
		if redemption.ProductCode == billing.ProductUnlimited {
			capacityText = "unlimited"
		}
		return "[Anducore DMC] Promotional grant redeemed",
			"Hello, " + account.DisplayName + ".\n\nA promotional grant has been redeemed on your Anducore commercial account:\n\nBenefit: " + benefit + "\nInstallation: " + installation.Name + " (" + installation.ID + ")\nGranted capacity: " + capacityText + "\nValid until: " + expires + "\n\nThe capacity enters the next license token issued or renewed for the installation — no action on the server is needed. If you do not recognize this redemption, contact support.\n\n— Anducore Team"
	}
	return "[Anducore DMC] Concessão promocional resgatada",
		"Olá, " + account.DisplayName + ".\n\nUma concessão promocional foi resgatada na sua conta comercial Anducore:\n\nBenefício: " + benefit + "\nInstalação: " + installation.Name + " (" + installation.ID + ")\nCapacidade concedida: " + capacityText + "\nVálida até: " + expires + "\n\nA capacidade entra no próximo token de licença emitido ou renovado para a instalação — nenhuma ação no servidor é necessária. Se você não reconhece este resgate, contate o suporte.\n\n— Equipe Anducore"
}
