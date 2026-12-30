package mx

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"net"
	"net/netip"
	"net/textproto"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/publicsuffix"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/spamfilter"
	"github.com/ziyan/teanode/internal/util/arc"
	"github.com/ziyan/teanode/internal/util/authres"
	"github.com/ziyan/teanode/internal/util/deferutil"
	"github.com/ziyan/teanode/internal/util/dkim"
	"github.com/ziyan/teanode/internal/util/dmarc"
	"github.com/ziyan/teanode/internal/util/errorprefix"
	"github.com/ziyan/teanode/internal/util/mailparse"
	"github.com/ziyan/teanode/internal/util/spf"
)

// see https://support.google.com/mail/answer/6590
var blockedExtensions = map[string]bool{
	".ade":         true,
	".adp":         true,
	".apk":         true,
	".appx":        true,
	".appxbundle":  true,
	".bat":         true,
	".cab":         true,
	".chm":         true,
	".cmd":         true,
	".com":         true,
	".cpl":         true,
	".dll":         true,
	".dmg":         true,
	".ex":          true,
	".ex_":         true,
	".exe":         true,
	".hta":         true,
	".htm":         true,
	".html":        true,
	".ins":         true,
	".iso":         true,
	".isp":         true,
	".jar":         true,
	".js":          true,
	".jse":         true,
	".lib":         true,
	".lnk":         true,
	".mde":         true,
	".msc":         true,
	".msi":         true,
	".msix":        true,
	".msixbundle":  true,
	".msp":         true,
	".mst":         true,
	".nsh":         true,
	".pif":         true,
	".ps1":         true,
	".scr":         true,
	".sct":         true,
	".shb":         true,
	".sys":         true,
	".teanodetest": true,
	".vb":          true,
	".vbe":         true,
	".vbs":         true,
	".vxd":         true,
	".wsc":         true,
	".wsf":         true,
	".wsh":         true,
}

func (self *exchange) formatReceivedHeader(envelope *mailparse.Envelope) string {
	comment := "insecure"
	if envelope.TLS != nil {
		comment = fmt.Sprintf("version=%s cipher=%s", getTlsVersion(envelope.TLS), getTlsCipherSuite(envelope.TLS))
	}
	rdns := envelope.RDNS
	if rdns == "" {
		rdns = "unknown"
	}

	// What the sender called itself. A message submitted over the API never
	// said: there is no greeting in an HTTP request, and the header came out
	// as "from  (unknown [address])" — a from clause with nothing in it,
	// which is not what RFC 5321 describes and reads as a bug to anybody
	// looking at the source. The address literal is the honest answer, and is
	// a form the grammar allows.
	hello := envelope.Hello
	if strings.TrimSpace(hello) == "" {
		hello = fmt.Sprintf("[%s]", envelope.IP)
	}

	return mailparse.UnsplitHeader("Received", strings.Join([]string{
		fmt.Sprintf("from %s (%s [%s])", hello, rdns, envelope.IP),
		fmt.Sprintf(" by %s (%s) id %s", self.receivedBy(envelope), self.settings.Service, envelope.ID),
		fmt.Sprintf(" for <%s>", envelope.Recipients[0]),
		fmt.Sprintf(" (%s);", comment),
		fmt.Sprintf(" %s", envelope.ReceivedAt.Format("Mon, 02 Jan 2006 15:04:05 -0700 (MST)")),
	}, "\r\n"))
}

func (self *exchange) formatAuthenticationResultsHeader(envelope *mailparse.Envelope, results []authres.Result) string {
	return mailparse.UnsplitHeader("Authentication-Results", authres.Format(self.receivedBy(envelope), results))
}

// receivedBy is the name to report as the host that received a message: the
// one the sender actually reached.
//
// It used to be server.name for every message, which is one name for a server
// that answers to many. A sender that looked up example.net, was given
// mx.example.net and connected to it was then told, in the message it had just
// delivered, that it had reached a host in somebody else's domain. That is
// both wrong and the last place the association between one operator's domains
// was still written down, after the DNS stopped saying it.
//
// The sender's own statement first. A TLS client says which name it is trying
// to reach before the handshake completes, and that is exactly the question
// being answered here. Almost every sender uses TLS and almost all of those
// send the name.
//
// Failing that, the recipient's domain. Mail for someone@example.net was
// delivered by a sender that looked up example.net's MX, so the name it used
// is the one that domain publishes — the same derivation the DNS panel shows,
// so the two cannot disagree. A message to recipients in two served domains
// has no single answer and falls through.
//
// Failing that, the server's own name, which is what a message for a domain
// this server does not serve gets. Such a message is refused anyway.
func (self *exchange) receivedBy(envelope *mailparse.Envelope) string {
	if envelope != nil && envelope.TLS != nil && envelope.TLS.ServerName != "" {
		return envelope.TLS.ServerName
	}

	if envelope != nil {
		configuration := self.config.Current()
		domains := self.allDomains()
		name := ""
		for _, recipient := range envelope.Recipients {
			_, recipientDomain := mailparse.SplitAddress(recipient)
			domain := self.domainByName(recipientDomain)
			if domain == nil {
				return self.settings.Server
			}
			host := configuration.MailHostFor(domain, domains)
			if name != "" && !strings.EqualFold(name, host) {
				return self.settings.Server
			}
			name = host
		}
		if name != "" {
			return name
		}
	}

	return self.settings.Server
}

// ownNames are the names this server answers to, for deciding whether a
// header claiming to be from it is a forgery.
//
// Every one of them is this server's own: what it is configured as, the mail
// hosts of the domains it serves, and the name it stamps on this message. Not
// receivedBy, which prefers the name the client asked for in its TLS hello --
// a sender who picks their own SNI would then be the only one whose forged
// header is kept, since the comparison is against the name they chose rather
// than against a name this server owns. They could then leave behind an
// Authentication-Results naming the real MX and saying whatever they liked
// about DKIM and DMARC, which travels with the message to every reader after
// this one.
func (self *exchange) ownNames(envelope *mailparse.Envelope) []string {
	own := make([]string, 0, 4)
	if self.settings != nil && self.settings.Server != "" {
		own = append(own, self.settings.Server)
	}
	configuration := self.config.Current()
	if configuration != nil {
		domains := self.allDomains()
		for _, name := range configuration.Server.MailServers {
			if trimmed := strings.TrimSpace(name); trimmed != "" {
				own = append(own, trimmed)
			}
		}
		for _, domain := range domains {
			if host := configuration.MailHostFor(domain, domains); host != "" {
				own = append(own, host)
			}
		}
	}
	// And the name this server is about to stamp, when that is one of its
	// own rather than the client's choosing.
	if stamped := self.receivedBy(envelope); stamped != "" {
		for _, name := range own {
			if strings.EqualFold(name, stamped) {
				return own
			}
		}
	}
	return own
}

func (self *exchange) formatReceivedSpfHeader(results []authres.Result, envelope *mailparse.Envelope) string {
	for _, result := range results {
		spfResult, ok := result.(*authres.SPFResult)
		if !ok {
			continue
		}
		switch spfResult.Value {
		case authres.ResultPass:
			return mailparse.UnsplitHeader("Received-SPF", fmt.Sprintf("pass (%s: domain of %s designates %s as permitted sender) client-ip=%s;", self.settings.Server, spfResult.From, envelope.IP, envelope.IP))
		default:
			return mailparse.UnsplitHeader("Received-SPF", fmt.Sprintf("%s (%s: domain of %s does not designate %s as permitted sender) client-ip=%s;", spfResult.Value, self.settings.Server, spfResult.From, envelope.IP, envelope.IP))
		}
	}
	return mailparse.UnsplitHeader("Received-SPF", fmt.Sprintf("none (%s: domain of %s does not designate %s as permitted sender) client-ip=%s;", self.settings.Server, envelope.Sender, envelope.IP, envelope.IP))
}

func getTlsVersion(tlsConnectionState *tls.ConnectionState) string {
	if tlsConnectionState != nil {
		switch tlsConnectionState.Version {
		case tls.VersionTLS10:
			return "TLS1_0"
		case tls.VersionTLS11:
			return "TLS1_1"
		case tls.VersionTLS12:
			return "TLS1_2"
		case tls.VersionTLS13:
			return "TLS1_3"
		}
		return "TLS"
	}
	return ""
}

func getTlsCipherSuite(tlsConnectionState *tls.ConnectionState) string {
	if tlsConnectionState != nil {
		return tls.CipherSuiteName(tlsConnectionState.CipherSuite)
	}
	return ""
}

type authenticatorReturn struct {
	authenticationResults models.AuthenticationResults
	results               []authres.Result
	err                   error
}

type authenticator struct {
	ctx     context.Context
	cancel  context.CancelFunc
	done    chan authenticatorReturn
	workers int
}

func newAuthenticator(ctx context.Context) *authenticator {
	self := &authenticator{
		done: make(chan authenticatorReturn),
	}
	self.ctx, self.cancel = context.WithCancel(ctx)
	return self
}

func (self *authenticator) stop() {
	self.cancel()
}

func (self *authenticator) do(authenticate func(ctx context.Context) (models.AuthenticationResults, []authres.Result, error)) {
	self.workers++
	go func() {
		defer deferutil.Recover()
		authenticationResults, results, err := authenticate(self.ctx)
		self.done <- authenticatorReturn{authenticationResults, results, err}
	}()
}

func (self *authenticator) wait() (models.AuthenticationResults, []authres.Result, error) {
	var err error
	var authenticationResults models.AuthenticationResults
	var results []authres.Result
	for self.workers > 0 {
		returnValue := <-self.done
		self.workers--
		if returnValue.authenticationResults.FromMX != nil {
			authenticationResults.FromMX = returnValue.authenticationResults.FromMX
		}
		if returnValue.authenticationResults.SenderMX != nil {
			authenticationResults.SenderMX = returnValue.authenticationResults.SenderMX
		}
		if returnValue.authenticationResults.DMARC != nil {
			authenticationResults.DMARC = returnValue.authenticationResults.DMARC
		}
		if returnValue.authenticationResults.SPF != nil {
			authenticationResults.SPF = returnValue.authenticationResults.SPF
		}
		if returnValue.authenticationResults.DKIMs != nil {
			authenticationResults.DKIMs = returnValue.authenticationResults.DKIMs
		}
		if returnValue.authenticationResults.ARC != nil {
			authenticationResults.ARC = returnValue.authenticationResults.ARC
		}
		if returnValue.authenticationResults.Antivirus != nil {
			authenticationResults.Antivirus = returnValue.authenticationResults.Antivirus
		}
		if returnValue.authenticationResults.SpamFilter != nil {
			authenticationResults.SpamFilter = returnValue.authenticationResults.SpamFilter
		}
		if returnValue.authenticationResults.ContentFilter != nil {
			authenticationResults.ContentFilter = returnValue.authenticationResults.ContentFilter
		}
		results = append(results, returnValue.results...)
		if returnValue.err != nil {
			// cancel() // cancel the others
			if err == nil {
				err = returnValue.err
			}
			authenticationResults.Errors = append(authenticationResults.Errors, errorprefix.ForPerson(returnValue.err))
		}
	}
	return authenticationResults, results, err
}

func (self *exchange) checkFromMx(authenticator *authenticator, from string) {
	authenticator.do(func(ctx context.Context) (models.AuthenticationResults, []authres.Result, error) {
		_, fromDomain := mailparse.SplitAddress(from)
		mxs, _ := self.resolver.LookupMX(ctx, fromDomain)
		if len(mxs) == 0 {
			// if there is no mx record for the original from domain
			// try tld plus 1, some domain like to send no-reply email from a subdomain
			if effectiveDomain, err := publicsuffix.EffectiveTLDPlusOne(fromDomain); err == nil && effectiveDomain != fromDomain {
				fromDomain = effectiveDomain
				mxs, _ = self.resolver.LookupMX(ctx, fromDomain)
			}
		}
		mailServers := make([]string, 0, len(mxs))
		for _, mx := range mxs {
			mailServers = append(mailServers, mx.Host)
		}
		// A From domain with no mail servers is not refused here: whether
		// it is depends on DMARC, which the other check finds, so the
		// verdict is fromMailServersVerdict's once both are in.
		return models.AuthenticationResults{
			FromMX: &models.MXResult{
				Domain:      fromDomain,
				MailServers: mailServers,
			},
		}, nil, nil
	})
}

// fromMailServersVerdict refuses mail whose From domain has no mail servers,
// unless DMARC passed for it. A domain that takes no mail is a common mark of
// forged mail, but also of a sender's no-reply domain: a utility's bills come
// from a domain with no mail servers and a reject policy, signed properly,
// and were refused, forwarded or not. Mail that passes DMARC, here or at a
// trusted forwarder, is the domain's own.
func fromMailServersVerdict(authenticationResults models.AuthenticationResults) error {
	if authenticationResults.FromMX == nil || len(authenticationResults.FromMX.MailServers) > 0 {
		return nil
	}
	if authenticationResults.DMARC.IsPassed() {
		return nil
	}
	return mailparse.ErrInvalidFromMX
}

func (self *exchange) checkSenderMx(authenticator *authenticator, envelope *mailparse.Envelope) {
	authenticator.do(func(ctx context.Context) (models.AuthenticationResults, []authres.Result, error) {
		_, senderDomain := mailparse.SplitAddress(envelope.Sender)
		mxs, _ := self.resolver.LookupMX(ctx, senderDomain)
		mailServers := make([]string, 0, len(mxs))
		for _, mx := range mxs {
			mailServers = append(mailServers, mx.Host)
		}
		authenticationResults := models.AuthenticationResults{
			SenderMX: &models.MXResult{
				Domain:      senderDomain,
				MailServers: mailServers,
			},
		}
		if len(mailServers) == 0 {
			return authenticationResults, nil, mailparse.ErrInvalidSenderMX
		}
		return authenticationResults, nil, nil
	})
}

func (self *exchange) checkDmarcSpfDkim(authenticator *authenticator, from string, envelope *mailparse.Envelope, headers []string, body []byte) {
	authenticator.do(func(ctx context.Context) (models.AuthenticationResults, []authres.Result, error) {
		_, fromDomain := mailparse.SplitAddress(from)
		_, senderDomain := mailparse.SplitAddress(envelope.Sender)

		var waitGroup sync.WaitGroup

		// dmarc
		var dmarcPolicy *dmarc.Discovery
		var dmarcErr error
		waitGroup.Add(1)
		go func() {
			defer deferutil.Recover()
			defer waitGroup.Done()
			// Discover rather than Lookup: a sender using a subdomain, which
			// is most bulk senders, publishes nothing at that name and is
			// governed by the organizational domain above it.
			dmarcPolicy, dmarcErr = dmarc.Discover(ctx, fromDomain, &dmarc.LookupOptions{
				Resolver: self.resolver,
			})
		}()

		// spf
		var spfResult spf.Result
		var spfErr error
		waitGroup.Add(1)
		go func() {
			defer deferutil.Recover()
			defer waitGroup.Done()
			spfResult, spfErr = spf.Check(ctx, envelope.IP, senderDomain, envelope.Sender, &spf.CheckOptions{
				Resolver: self.resolver,
			})
		}()

		// dkim
		var dkimResults []*dkim.Verification
		var dkimErr error
		waitGroup.Add(1)
		go func() {
			defer deferutil.Recover()
			defer waitGroup.Done()
			dkimResults, dkimErr = dkim.Verify(ctx, headers, body, self.resolver)
		}()

		// wait for all
		waitGroup.Wait()

		// construct result
		authenticationResults := models.AuthenticationResults{
			SPF: &models.SPFResult{
				Domain: senderDomain,
				IP:     envelope.IP.String(),
				Result: string(spfResult),
			},
			DKIMs: make([]*models.DKIMResult, 0, len(dkimResults)),
		}
		for _, dkimResult := range dkimResults {
			authenticationResults.DKIMs = append(authenticationResults.DKIMs, &models.DKIMResult{
				Result:     string(dkimResult.Result),
				Domain:     dkimResult.Domain,
				Selector:   dkimResult.Selector,
				Identifier: dkimResult.Identifier,
			})
		}
		dmarcResult := authres.ResultNone
		if dmarcPolicy != nil && dmarcPolicy.Record != nil {
			dmarcRecord := dmarcPolicy.Record
			spfPassedAndAligned := spfResult == spf.ResultPass && dmarc.IsAligned(senderDomain, fromDomain, dmarcRecord.SPFAlignment)
			dkimPassedAndAligned := false
			for _, dkimResult := range dkimResults {
				if dkimResult.Result == dkim.ResultPass && dmarc.IsAligned(dkimResult.Domain, fromDomain, dmarcRecord.DKIMAlignment) {
					dkimPassedAndAligned = true
				}
			}
			if spfPassedAndAligned || dkimPassedAndAligned {
				dmarcResult = authres.ResultPass
			} else {
				dmarcResult = authres.ResultFail
			}
			authenticationResults.DMARC = &models.DMARCResult{
				Domain: fromDomain,
				// The policy that actually applies, which for a record found
				// above the sender is its subdomain policy.
				Policy:          string(dmarcPolicy.Policy()),
				SubdomainPolicy: string(dmarcRecord.SubdomainPolicy),
				DKIMAlignment:   string(dmarcRecord.DKIMAlignment),
				SPFAlignment:    string(dmarcRecord.SPFAlignment),
				Result:          string(dmarcResult),
			}
			// Named, so a reader of the stored results can tell a sender's own
			// policy from one inherited from the domain above it.
			if dmarcPolicy.Organizational {
				authenticationResults.DMARC.PolicyDomain = dmarcPolicy.Domain
			}
			if dmarcResult == authres.ResultFail {
				authenticationResults.DMARC.PassedAtForwarderDomain = forwarderThatPassedDmarc(ctx, headers, body, fromDomain, self.resolver)
			}
			log.Debugf("found dmarc record for %q at %q: %v, spfPassedAndAligned = %v, dkimPassedAndAligned = %v", fromDomain, dmarcPolicy.Domain, dmarcRecord, spfPassedAndAligned, dkimPassedAndAligned)
		}

		// An SPF error is what the evaluator found on the way to its result
		// — a record that would not parse, a lookup that failed, the lookup
		// limit — and the result already says what to make of it. Refusing
		// here, before DMARC had been consulted, bounced Amazon's order
		// confirmations: two aligned signatures, DMARC passing, and SPF
		// "permerror" because this host's resolver mangles the sixty-record
		// TXT answer for the retailer's apex domain that its record includes.
		if spfErr != nil {
			log.Warningf("spf check for ip %q, domain %q, sender %q, gave %q: %s", envelope.IP, senderDomain, envelope.Sender, spfResult, spfErr)
		}
		// A verification error is not a failed signature. It means the key
		// could not be fetched or read — a resolver hiccup, a malformed
		// record at the signer's end — and RFC 6376 §6.1.2 says that makes
		// the signature unverifiable, not the message rejectable. Refusing
		// here with a permanent 550 bounced a school's mail sent through
		// SparkPost, with SPF passing, over a key lookup. Logged, recorded as
		// no signature verdict, and left to DMARC and the spam filter.
		if dkimErr != nil {
			log.Warningf("could not verify dkim for sender %q: %s", envelope.Sender, dkimErr)
		}
		if dmarcErr != nil {
			log.Errorf("failed to verify dmarc: %s", dmarcErr)
			return authenticationResults, nil, mailparse.ErrDMARCAlignmentFailed
		}

		enforcedDmarcResult := dmarcResult
		if authenticationResults.DMARC.IsPassed() {
			enforcedDmarcResult = authres.ResultPass
		}
		if err := authenticationVerdict(spfResult, dkimResults, enforcedDmarcResult, dmarcPolicy); err != nil {
			log.Errorf("refusing mail from ip %q, domain %q, sender %q: spf %q, dmarc %q: %s", envelope.IP, senderDomain, envelope.Sender, spfResult, dmarcResult, err)
			return authenticationResults, nil, err
		}

		// construct results
		results := make([]authres.Result, 0, len(dkimResults)+2)
		results = append(results, &authres.SPFResult{
			Value: authres.ResultValue(spfResult),
			From:  senderDomain,
			Helo:  envelope.Hello,
		})
		for _, dkimResult := range dkimResults {
			results = append(results, &authres.DKIMResult{
				Value:      authres.ResultValue(dkimResult.Result),
				Domain:     dkimResult.Domain,
				Identifier: dkimResult.Identifier,
			})
		}
		results = append(results, &authres.DMARCResult{
			Value: dmarcResult,
			From:  fromDomain,
		})
		return authenticationResults, results, nil
	})
}

// trustedForwarderDomains are the mail services whose ARC seal is taken as
// proof that a message passed DMARC before they forwarded it. Forwarding from
// one of them rewrites the envelope sender, so SPF no longer aligns, and can
// alter the message enough to break the original signature, so DMARC fails
// here on mail its sender sent properly; under a reject policy it bounced.
// A seal is only as good as the service behind it: a domain belongs here
// when anyone can forward mail through it but nobody can make it record a
// result it did not find.
var trustedForwarderDomains = map[string]bool{
	"google.com": true,
}

// forwarderThatPassedDmarc is the domain of the trusted forwarder whose
// valid ARC seal records the message passing DMARC for its From domain when
// it arrived there, or empty when there is none. Only the newest seal is
// asked: that is the service that handed the message over, and the chain's
// validity is what makes its record trustworthy.
func forwarderThatPassedDmarc(ctx context.Context, headers []string, body []byte, fromDomain string, resolver arc.Resolver) string {
	validation, err := arc.Validate(ctx, headers, body, resolver)
	if err != nil || validation.Status != arc.StatusPass || !trustedForwarderDomains[validation.SealerDomain] {
		return ""
	}
	if !sealerFoundDmarcPass(validation.SealerAuthenticationResults, fromDomain) {
		return ""
	}
	return validation.SealerDomain
}

// sealerFoundDmarcPass is whether a forwarder's recorded results say DMARC
// passed for the From domain. A forwarder may name the domain whose policy it
// applied rather than the From domain itself: Gmail records a sender's
// subdomain under its organizational domain. So the two are compared by
// organizational domain, which is also how relaxed alignment compares them.
func sealerFoundDmarcPass(sealerAuthenticationResults, fromDomain string) bool {
	_, results, err := authres.Parse(sealerAuthenticationResults)
	if err != nil {
		return false
	}
	for _, result := range results {
		dmarcResult, ok := result.(*authres.DMARCResult)
		if ok && dmarcResult.Value == authres.ResultPass && isSameOrganization(dmarcResult.From, fromDomain) {
			return true
		}
	}
	return false
}

// isSameOrganization says two domains have the same organizational domain.
func isSameOrganization(first, second string) bool {
	first, second = strings.ToLower(strings.TrimSuffix(first, ".")), strings.ToLower(strings.TrimSuffix(second, "."))
	if first == "" || second == "" {
		return false
	}
	return dmarc.OrganizationalDomain(first) == dmarc.OrganizationalDomain(second)
}

func (self *exchange) checkArc(authenticator *authenticator, headers []string, body []byte) {
	authenticator.do(func(ctx context.Context) (models.AuthenticationResults, []authres.Result, error) {
		authenticationResults := models.AuthenticationResults{
			ARC: &models.ARCResult{
				Result: "fail",
			},
		}
		// A chain that cannot be validated is a failed chain, RFC 8617
		// §5.2, and a failed chain is a result the next hop reads, not a
		// reason to refuse the message: nothing here rests on ARC passing.
		// A sealer's expired key, or a resolver that did not answer,
		// used to bounce the message with a permanent error.
		arcResult, err := arc.Validate(ctx, headers, body, self.resolver)
		if err != nil {
			log.Warningf("could not verify arc: %s", err)
			return authenticationResults, []authres.Result{&authres.ARCResult{Value: authres.ResultFail}}, nil
		}
		authenticationResults.ARC.Result = string(arcResult.Status)
		authenticationResults.ARC.Instances = arcResult.Instances
		results := make([]authres.Result, 0, 1)
		switch arcResult.Status {
		case arc.StatusPass:
			results = append(results, &authres.ARCResult{
				Value: authres.ResultPass,
			})
		}
		return authenticationResults, results, nil
	})
}

func (self *exchange) checkContent(authenticator *authenticator, headers []string, body []byte) {
	authenticator.do(func(ctx context.Context) (models.AuthenticationResults, []authres.Result, error) {
		unsafeExtensionsMap := make(map[string]bool)
		if err := mailparse.TraverseParts(headers, body, func(header textproto.MIMEHeader, reader io.Reader) error {
			// check extension in Content-Type
			if contentType := header.Get("Content-Type"); contentType != "" {
				_, contentTypeParameters, _ := mime.ParseMediaType(contentType)
				if extension := strings.ToLower(filepath.Ext(contentTypeParameters["name"])); blockedExtensions[extension] {
					unsafeExtensionsMap[extension] = true
				}
			}

			// check extension in Content-Disposition
			if contentDisposition := header.Get("Content-Disposition"); contentDisposition != "" {
				_, contentDispositionParameters, _ := mime.ParseMediaType(header.Get("Content-Disposition"))
				if extension := strings.ToLower(filepath.Ext(contentDispositionParameters["filename"])); blockedExtensions[extension] {
					unsafeExtensionsMap[extension] = true
				}
			}
			return nil
		}); err != nil {
			return models.AuthenticationResults{}, nil, err
		}
		unsafeExtensions := make([]string, 0, len(unsafeExtensionsMap))
		for unsafeExtension := range unsafeExtensionsMap {
			unsafeExtensions = append(unsafeExtensions, unsafeExtension)
		}
		authenticationResults := models.AuthenticationResults{
			ContentFilter: &models.ContentFilterResult{
				UnsafeExtensions: unsafeExtensions,
			},
		}
		if len(unsafeExtensions) > 0 {
			return authenticationResults, nil, mailparse.ErrProhibitedFileExtension
		}
		return authenticationResults, nil, nil
	})
}

func (self *exchange) checkVirus(authenticator *authenticator, headers []string, body []byte) {
	if self.clamav == nil {
		return
	}
	authenticator.do(func(ctx context.Context) (models.AuthenticationResults, []authres.Result, error) {
		virusesMap := make(map[string]bool)
		if err := mailparse.TraverseParts(headers, body, func(header textproto.MIMEHeader, reader io.Reader) error {
			switch header.Get("Content-Transfer-Encoding") {
			case "base64":
				reader = base64.NewDecoder(base64.StdEncoding, reader)
			}

			// check content for virus
			start := time.Now()
			virus, err := self.clamav.Scan(ctx, reader)
			if err != nil {
				log.Warningf("failed to scan virus: %s", err)
				return nil
			}
			log.Debugf("clamav: took %s to scan for virus, result is %q", time.Since(start), virus)
			if virus != "" {
				virusesMap[virus] = true
			}
			return nil
		}); err != nil {
			return models.AuthenticationResults{}, nil, err
		}
		viruses := make([]string, 0, len(virusesMap))
		for virus := range virusesMap {
			viruses = append(viruses, virus)
		}
		authenticationResults := models.AuthenticationResults{
			Antivirus: &models.AntivirusResult{
				Viruses: viruses,
			},
		}
		if len(viruses) > 0 {
			return authenticationResults, nil, mailparse.ErrVirusDetected
		}
		return authenticationResults, nil, nil
	})
}

// checkSpam scores the message, after the other checks have finished.
//
// It runs on its own rather than alongside them, because the built-in filter
// reads what they established: SPF, DKIM, DMARC and ARC are inputs to the
// score, and while the checks all ran together those answers did not exist
// yet at this point. The cost of giving up that concurrency is small — the
// built-in filter does no lookups of its own — and the alternative is scoring
// a message while ignoring what the server just learned about it.
//
// A filter that fails does not reject mail. Spam scoring is advisory, and a
// broken scorer that bounced messages would be worse than no scorer at all,
// so the error is logged and the message goes on unscored.
func (self *exchange) checkSpam(
	ctx context.Context,
	envelope *mailparse.Envelope,
	mail *models.Mail,
	scoreThreshold float64,
) error {
	if self.spamFilter == nil {
		return nil
	}

	start := time.Now()
	message := &spamfilter.Message{
		Headers:        mail.Headers,
		Body:           mail.Body,
		Authentication: &mail.AuthenticationResults,
		ReverseName:    envelope.RDNS,
		Location:       envelope.Location,
		HelloName:      envelope.Hello,
		Encrypted:      envelope.TLS != nil,
		ServerName:     self.config.Current().Server.Name,
		Authenticated:  envelope.CredentialID != "",
	}
	if envelope.IP != nil {
		if address, ok := netip.AddrFromSlice(envelope.IP); ok {
			message.RemoteAddress = address.Unmap()
		}
	}

	spamResult, err := self.spamFilter.Check(ctx, message)
	if err != nil {
		log.Warningf("failed to check spam: %s", err)
		return nil
	}
	if spamResult == nil {
		return nil
	}
	log.Debugf("spam filter: took %s to check for spam: score = %f, symbols = %v",
		time.Since(start), spamResult.Score, spamResult.Symbols)

	spamResult.Result = "pass"
	if spamResult.Score > scoreThreshold {
		spamResult.Result = "fail"
	}
	mail.AuthenticationResults.SpamFilter = spamResult

	if spamResult.Score > scoreThreshold {
		return mailparse.ErrSpamCheckFailed
	}
	return nil
}

func (self *exchange) checkIp(ctx context.Context, ip net.IP, timeout time.Duration) string {
	ctxWithTimeout, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	addresses, err := self.resolver.LookupAddr(ctxWithTimeout, ip.String())
	if err != nil {
		log.Warningf("reverse dns lookup for %q failed: %s", ip, err)
		return ""
	}
	for _, address := range addresses {
		resolutions, err := self.resolver.LookupIPAddr(ctxWithTimeout, address)
		if err != nil {
			log.Warningf("failed to resolve domain %q: %s", address, err)
			continue
		}
		for _, resolution := range resolutions {
			if ip.Equal(resolution.IP) {
				return address
			}
		}
	}
	return ""
}

func (self *exchange) matchAliases(tx db.Transaction, domain *models.Domain, recipientAlias string, mail *models.Mail) ([]*models.Delivery, error) {
	// An import address (statements, tax documents) is decided first, so
	// an alias whose pattern happens to take plus addressing does not file
	// the files as ordinary mail. One naming a person's mailbox that does not pass
	// is refused there rather than matched here, where a catch-all would
	// take it.
	if deliveries, isStatement, err := self.matchStatementImport(tx, domain, recipientAlias, mail); err != nil || isStatement {
		return deliveries, err
	}
	aliases := self.matchingAliases(domain, recipientAlias)
	if len(aliases) == 0 {
		return nil, nil
	}
	recipient := mailparse.UnsplitAddress(recipientAlias, domain.Domain)

	// find all recipient addresses
	var deliveries []*models.Delivery
	for _, alias := range aliases {
		self.trackAliasUsageAfterCommit(tx, mail.ReceivedAt, alias.ID, aliasUsage{
			bytesReceived: mail.Size,
			mailsAccepted: 1,
		})
		var deliver bool
		switch alias.Kind {
		case models.AliasKindEmail:
			deliver = alias.Email != ""
		case models.AliasKindWebhook:
			deliver = alias.Webhook != ""
		case models.AliasKindMailServer:
			deliver = alias.MailServer != nil && alias.MailServer.Host != ""
		case models.AliasKindMailbox:
			// Placed in the mailbox now, in this transaction; the delivery
			// row says so and is not queued.
			mailbox, err := tx.GetMailbox(alias.MailboxID)
			if err != nil {
				return nil, err
			}
			if mailbox == nil {
				log.Warningf("alias %q delivers into mailbox %q, which no longer exists", alias.ID, alias.MailboxID)
				continue
			}
			if isTaking, err := takesMail(tx, mailbox); err != nil {
				return nil, err
			} else if !isTaking {
				log.Noticef("not delivering message %q to %q: the account that owns mailbox %q is disabled", mail.ID, recipient, mailbox.ID)
				continue
			}
			delivery, err := self.deliverToMailbox(tx, mailbox, alias, recipient, mail)
			if err != nil {
				return nil, err
			}
			if delivery != nil {
				deliveries = append(deliveries, delivery)
			}
			continue
		}
		if deliver {
			deliveries = append(deliveries, &models.Delivery{
				MailID:    mail.ID,
				Mail:      mail,
				AliasID:   alias.ID,
				Alias:     alias,
				Recipient: recipient,
				Kind:      models.DeliveryKindForward,
			})
		}
	}
	return deliveries, nil
}

// dkimVerdict decides, for a sender with no DMARC policy, whether the DKIM
// results alone are grounds to refuse the message.
//
// They almost never are. Mail through a forwarder or a relay carries two
// signatures — the original, broken in transit, and the relay's, intact —
// and refusing on the first non-passing one bounced ten legitimate messages
// through Apple's private relay in six days, all with SPF passing and one
// valid signature each. RFC 6376 §6.3: verifiers should not reject a message
// solely on a failed signature.
//
// So a message is refused here only when it carries signatures, none of them
// verify, and SPF did not pass either — the one combination where nothing at
// all vouches for it.
// authenticationVerdict is whether a message is refused on what SPF, DKIM and
// DMARC said, and with which reply.
//
// A failed alignment is refused only when the sender asked for that. DMARC's
// "p=none" asks for reports and no action, and "quarantine" asks for
// suspicion rather than refusal: a message under either is held to the same
// tests as one from a domain with no policy at all, with the failure recorded
// for the spam filter and the mailbox to act on. Refusing every failure
// regardless of policy bounced mail from every domain that had only begun to
// monitor — which, since the reserved example domains grew reject policies,
// was also every message a developer could send a local server.
//
// When DMARC passed, SPF and DKIM are not asked again: the sender's own
// policy is satisfied, whatever either check said on its own. Otherwise SPF
// "fail" is refused, SPF "temperror" is refused temporarily so the sender
// tries again once the lookup works, and SPF "permerror" — a record that
// will not evaluate, or a lookup this host could not complete — counts for
// nothing, as RFC 7208 section 8.7 allows, leaving the message to what DKIM
// says. Refusing it outright turned a broken record, or a broken resolver,
// into a bounce of mail the signatures vouched for.
func authenticationVerdict(spfResult spf.Result, dkimResults []*dkim.Verification, dmarcResult authres.ResultValue, dmarcPolicy *dmarc.Discovery) error {
	enforced := dmarcResult
	if dmarcResult == authres.ResultFail && dmarcPolicy.Policy() != dmarc.PolicyReject {
		enforced = authres.ResultNone
	}
	switch enforced {
	case authres.ResultPass:
		return nil
	case authres.ResultFail:
		return mailparse.ErrDMARCAlignmentFailed
	}
	switch spfResult {
	case spf.ResultTempError:
		return mailparse.ErrSPFTemporaryError
	case spf.ResultFail:
		return mailparse.ErrSPFValidationFailed
	}
	return dkimVerdict(dkimResults, spfResult)
}

func dkimVerdict(results []*dkim.Verification, spfResult spf.Result) error {
	if len(results) == 0 || spfResult == spf.ResultPass {
		return nil
	}
	for _, result := range results {
		if result.Result == dkim.ResultPass {
			return nil
		}
	}
	return mailparse.ErrDKIMVerificationFailed
}

// withoutOwnAuthenticationResults is a message's headers with any
// Authentication-Results that names this server as its author removed. The
// names that count as this server's are the one it answers as for this
// message and the one it is configured as, which are what it writes.
func (self *exchange) withoutOwnAuthenticationResults(envelope *mailparse.Envelope) []string {
	own := self.ownNames(envelope)
	kept := make([]string, 0, len(envelope.Headers))
	for _, header := range envelope.Headers {
		key, value := mailparse.SplitHeader(header)
		if strings.EqualFold(key, "Authentication-Results") {
			identifier, _, err := authres.Parse(mailparse.DecodeHeaderValue(value))
			// A header this server cannot read is exactly a header it
			// cannot clear, so it goes. Keeping it was fail-open for a
			// control whose whole job is to drop anything claiming to be
			// ours.
			if err != nil {
				log.Warningf("removing an Authentication-Results header that cannot be read, on mail from %q: %s", envelope.Sender, err)
				continue
			}
			forged := false
			for _, name := range own {
				if name != "" && strings.EqualFold(strings.TrimSuffix(identifier, "."), strings.TrimSuffix(name, ".")) {
					forged = true
					break
				}
			}
			if forged {
				log.Warningf("removing an Authentication-Results header claiming to be from %q on mail from %q", identifier, envelope.Sender)
				continue
			}
		}
		kept = append(kept, header)
	}
	return kept
}
