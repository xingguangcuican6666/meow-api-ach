package controller

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	taskdto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	pluginruntime "github.com/QuantumNous/new-api/pkg/jsplugin"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	"github.com/QuantumNous/new-api/relay"
	"github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func relayHandler(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	var err *types.NewAPIError
	switch info.RelayMode {
	case relayconstant.RelayModeImagesGenerations, relayconstant.RelayModeImagesEdits:
		err = relay.ImageHelper(c, info)
	case relayconstant.RelayModeAudioSpeech:
		fallthrough
	case relayconstant.RelayModeAudioTranslation:
		fallthrough
	case relayconstant.RelayModeAudioTranscription:
		err = relay.AudioHelper(c, info)
	case relayconstant.RelayModeRerank:
		err = relay.RerankHelper(c, info)
	case relayconstant.RelayModeEmbeddings:
		err = relay.EmbeddingHelper(c, info)
	case relayconstant.RelayModeResponses, relayconstant.RelayModeResponsesCompact:
		err = relay.ResponsesHelper(c, info)
	case relayconstant.RelayModeAlphaSearch:
		err = relay.AlphaSearchHelper(c, info)
	default:
		err = relay.TextHelper(c, info)
	}
	return err
}

func geminiRelayHandler(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	var err *types.NewAPIError
	if strings.Contains(c.Request.URL.Path, "embed") {
		err = relay.GeminiEmbeddingHandler(c, info)
	} else {
		err = relay.GeminiHelper(c, info)
	}
	return err
}

func Relay(c *gin.Context, relayFormat types.RelayFormat) {

	requestId := c.GetString(common.RequestIdKey)
	//group := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
	//originalModel := common.GetContextKeyString(c, constant.ContextKeyOriginalModel)

	var (
		newAPIError *types.NewAPIError
		ws          *websocket.Conn
	)

	if relayFormat == types.RelayFormatOpenAIRealtime {
		var err error
		ws, err = upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			helper.WssError(c, ws, types.NewError(err, types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry()).ToOpenAIError())
			return
		}
		defer ws.Close()
	}

	defer func() {
		if newAPIError != nil {
			service.RecordRequestPolicyTermination(c, newAPIError)
			logger.LogError(c, fmt.Sprintf("relay error: %s", common.LocalLogPreview(newAPIError.Error())))
			// Standardize the client-facing message for upstream-origin errors
			// (feature-gated, non-admin) before it is projected. This is the
			// single non-streaming exit, so it covers RelayErrorHandler, the
			// 200-with-error-body channel adapters, and mid-flight errors
			// returned as NewAPIError. Err stays verbatim for the log above and
			// for retry/auto-disable classification.
			service.StandardizeUpstreamError(c, newAPIError)
			newAPIError.SetMessage(common.MessageWithRequestId(newAPIError.Error(), requestId))
			switch relayFormat {
			case types.RelayFormatOpenAIRealtime:
				helper.WssError(c, ws, newAPIError.ToOpenAIError())
			case types.RelayFormatClaude:
				c.JSON(newAPIError.StatusCode, gin.H{
					"type":  "error",
					"error": newAPIError.ToClaudeError(),
				})
			default:
				c.JSON(newAPIError.StatusCode, gin.H{
					"error": newAPIError.ToOpenAIError(),
				})
			}
		}
	}()

	request, err := helper.GetAndValidateRequest(c, relayFormat)
	if err != nil {
		// Map "request body too large" to 413 so clients can handle it correctly
		if common.IsRequestBodyTooLargeError(err) || errors.Is(err, common.ErrRequestBodyTooLarge) {
			newAPIError = types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusRequestEntityTooLarge, types.ErrOptionWithSkipRetry())
		} else {
			newAPIError = types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithStatusCode(http.StatusBadRequest), types.ErrOptionWithSkipRetry())
		}
		return
	}

	relayInfo, err := relaycommon.GenRelayInfo(c, relayFormat, request, ws)
	if err != nil {
		newAPIError = types.NewError(err, types.ErrorCodeGenRelayInfoFailed)
		return
	}

	defer func() {
		recovered := recover()
		resultErr := newAPIError
		if recovered != nil {
			resultErr = types.NewError(fmt.Errorf("relay panic: %v", recovered), types.ErrorCodeBadResponse)
		}
		if relayFormat != types.RelayFormatOpenAIRealtime {
			perfmetrics.RecordRelayResult(c.Request.Context(), relayInfo, resultErr)
		}
		if recovered != nil {
			panic(recovered)
		}
	}()

	if newAPIError = relay.PrepareRequestBilling(c, relayInfo); newAPIError != nil {
		return
	}
	defer func() {
		newAPIError = relay.RefundFailedRequestBilling(c, relayInfo, newAPIError)
	}()

	// Snapshot the harness quota headers now: BillingSource is settled and the
	// request has not been sent yet, and settlement happens after the response
	// body is already written.
	service.SnapshotHarnessUsageHeaders(c, relayInfo)

	retryParam := &service.RetryParam{
		Ctx:         c,
		TokenGroup:  relayInfo.TokenGroup,
		ModelName:   relayInfo.OriginModelName,
		RequestPath: c.Request.URL.Path,
		Retry:       common.GetPointer(0),
	}
	service.SetContextRetryParam(c, retryParam)
	relayInfo.RetryIndex = 0
	relayInfo.LastError = nil

	// channel and retrySameChannel outlive one iteration so an empty upstream
	// response can be retried on the very same channel and key instead of moving
	// on to the next candidate.
	var channel *model.Channel
	retrySameChannel := false
	// autoDisabledError keeps the real upstream error that triggered a channel
	// auto-disable during this request, so the final failure can be echoed.
	var autoDisabledError *types.NewAPIError
	// Ordered model-mapping queue for the selected channel: entries are tried
	// in JSON order (with their own retry counts) before the normal
	// channel-switching logic takes over.
	var modelMappingQueue []helper.ModelMappingQueueEntry
	queueEntryIndex, queueAttemptIndex := 0, 0
	// attemptedOnce marks the very first upstream attempt of the request, the
	// only one that feeds the per-user channel breaker.
	attemptedOnce := false
	// channelForcedAttempt marks an attempt granted by the selected channel's
	// own forced-retry rule after the global retry budget was spent. The
	// channel is kept for it: the rule asks to repeat the error on the channel
	// that produced it, and selection would only move the request elsewhere.
	// The rule never grants more extra attempts than the global budget does, so
	// a channel that keeps failing cannot hold the request forever.
	channelForcedAttempt := false
	channelForcedRetries := 0

	for ; retryParam.GetRetry() <= model.CurrentRequestPolicy().Routing.RetryTimes || channelForcedAttempt; retryParam.IncreaseRetry() {
		relayInfo.StreamStatus = nil
		relayInfo.PerformanceBusinessRejection = false
		relayInfo.PerformanceOutputTokens = 0
		relayInfo.RetryIndex = retryParam.GetRetry()
		if !channelForcedAttempt && (!retrySameChannel || channel == nil) {
			selectedChannel, channelErr := getChannel(c, relayInfo, retryParam)
			if channelErr != nil {
				if retryParam.Attempted() && newAPIError != nil {
					// Every remaining candidate was already attempted; stop with
					// the real upstream failure instead of a synthetic selection
					// error.
					logger.LogDebug(c, "no untried candidate remains, keeping the last upstream error")
					break
				}
				logger.LogError(c, channelErr.Error())
				newAPIError = channelErr
				break
			}
			channel = selectedChannel
			modelMappingQueue = helper.ResolveModelMappingQueue(common.GetContextKeyString(c, constant.ContextKeyChannelModelMapping), relayInfo.OriginModelName)
			queueEntryIndex, queueAttemptIndex = 0, 0
			// Start on the first mapping-queue entry not in per-(channel, model)
			// cooldown; stay on 0 when every entry is cooled (fail-open).
			if idx := helper.FirstHealthyMappingQueueEntry(channel.Id, modelMappingQueue, 0); idx >= 0 {
				queueEntryIndex = idx
			}
		}
		service.ApplyMultimodalFallbackModel(c, relayInfo)
		logger.LogDebug(c, "multimodal|attempt id=%s retry=%d channel=%d origin=%s upstream=%s pin=%q src=%d", c.GetString(common.RequestIdKey), retryParam.GetRetry(), channel.Id, relayInfo.OriginModelName, relayInfo.UpstreamModelName, common.GetContextKeyString(c, constant.ContextKeyMultimodalFallbackModel), common.GetContextKeyInt(c, constant.ContextKeyMultimodalSourceChannel))
		service.AppendUsedChannel(c, channel.Id)
		retryParam.MarkAttemptStarted()
		retryParam.MarkAttempt(channel)
		if billingErr := service.PrepareTieredBillingForSelectedGroup(c, relayInfo); billingErr != nil {
			newAPIError = billingErr
			break
		}

		bodyStorage, bodyErr := common.GetBodyStorage(c)
		if bodyErr != nil {
			// Ensure consistent 413 for oversized bodies even when error occurs later (e.g., retry path)
			if common.IsRequestBodyTooLargeError(bodyErr) || errors.Is(bodyErr, common.ErrRequestBodyTooLarge) {
				newAPIError = types.NewErrorWithStatusCode(bodyErr, types.ErrorCodeReadRequestBodyFailed, http.StatusRequestEntityTooLarge, types.ErrOptionWithSkipRetry())
			} else {
				newAPIError = types.NewErrorWithStatusCode(bodyErr, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
			}
			break
		}
		c.Request.Body = io.NopCloser(bodyStorage)

		if len(modelMappingQueue) > 0 {
			common.SetContextKey(c, constant.ContextKeyChannelModelMappingQueue, modelMappingQueue[queueEntryIndex].UpstreamModel)
		} else {
			common.SetContextKey(c, constant.ContextKeyChannelModelMappingQueue, "")
		}

		relayInfo.ResetFirstResponseTracking()
		attemptStart := time.Now()
		switch relayFormat {
		case types.RelayFormatOpenAIRealtime:
			newAPIError = relay.WssHelper(c, relayInfo)
		case types.RelayFormatClaude:
			newAPIError = relay.ClaudeHelper(c, relayInfo)
		case types.RelayFormatGemini:
			newAPIError = geminiRelayHandler(c, relayInfo)
		default:
			newAPIError = relayHandler(c, relayInfo)
		}

		// Every real upstream attempt feeds the per-(channel, model) cooldown
		// breaker under the upstream model this attempt actually used (the
		// mapping-queue entry when one is configured), so a bad mapped model
		// cools down on its own without poisoning its siblings; a slow streaming
		// first byte additionally arms the skip.
		attemptedModel := relayInfo.OriginModelName
		if len(modelMappingQueue) > 0 {
			attemptedModel = modelMappingQueue[queueEntryIndex].UpstreamModel
		}
		service.RecordChannelAttemptOutcome(channel.Id, attemptedModel, newAPIError != nil)
		// The channel error page keeps the last real failure of each pair until
		// that pair succeeds again. Client disconnects and local validation
		// errors leave the previous entry alone instead of clearing it.
		switch service.ClassifyChannelAttempt(relayInfo, newAPIError) {
		case service.AttemptFailed:
			service.RecordChannelAttemptFailure(c, channel.Id, attemptedModel, relayInfo.OriginModelName, service.MaskedChannelAttemptError(newAPIError))
		case service.AttemptHealthy:
			service.ClearChannelAttemptFailure(channel.Id, attemptedModel)
		}
		if newAPIError == nil && relayInfo.IsStream && relayInfo.HasSendResponse() {
			ttft := relayInfo.FirstResponseTime.Sub(attemptStart)
			service.RecordChannelSlowFirstByte(channel.Id, attemptedModel, ttft)
			// Selection weighting is keyed by the requested model name.
			model.RecordChannelTtft(channel.Id, relayInfo.OriginModelName, ttft)
		}
		if newAPIError != nil {
			// A stream that hung before its first byte must not absorb more
			// requests while the failure streak is still below the threshold.
			if types.IsStreamStallError(newAPIError) {
				service.RecordChannelFirstByteStall(channel.Id, attemptedModel)
			}
			// A model the upstream no longer serves gets a much longer skip;
			// single-entry mappings also cover the requested name so channel
			// selection avoids the pair outright.
			if types.IsModelMissingError(newAPIError) {
				missingModels := []string{attemptedModel}
				if len(modelMappingQueue) <= 1 && attemptedModel != relayInfo.OriginModelName {
					missingModels = append(missingModels, relayInfo.OriginModelName)
				}
				service.RecordChannelModelMissing(channel.Id, missingModels...)
			}
		}

		// The first attempt is the user's real request hitting its routed
		// channel; gateway-side retries (and mapping-queue attempts) below
		// never update the user breaker.
		if !attemptedOnce && channel != nil {
			attemptedOnce = true
			if userId := c.GetInt("id"); userId > 0 {
				if newAPIError != nil {
					service.RecordUserChannelFailure(userId, channel.Id, string(newAPIError.GetErrorCode()), newAPIError.Error())
				} else {
					service.ResetUserChannelFailures(userId, channel.Id)
				}
			}
		}

		if newAPIError == nil {
			service.MarkRequestPolicySuccess(c, relayInfo.StreamStatus)
			relayInfo.LastError = nil
			return
		}

		newAPIError = service.NormalizeViolationFeeError(newAPIError)
		relayInfo.LastError = newAPIError

		channelSettings := channel.GetOtherSettings()
		disabledNow := service.ProcessChannelError(c, *types.NewChannelError(channel.Id, channel.Type, channel.Name, channel.ChannelInfo.IsMultiKey, common.GetContextKeyString(c, constant.ContextKeyChannelKey), channel.GetAutoBan()), newAPIError, &channelSettings, true, relayInfo)
		if disabledNow {
			autoDisabledError = newAPIError
		}
		decision := service.DecideRelayRetry(c, newAPIError, model.CurrentRequestPolicy().Routing.RetryTimes-retryParam.GetRetry(), &channelSettings)
		service.RecordPolicyFailure(c, channel.Id, newAPIError, decision)

		// A failed mapping-queue entry moves to the next one on the same
		// channel; every attempt shares the request retry budget, so a queue
		// never grants extra upstream calls. Once the queue is exhausted the
		// original retry logic resumes. Skip-retry errors (request/billing
		// side) and auto-disable triggers end the queue. An entry that just
		// entered cooldown (streak reached, or a slow first byte) is abandoned
		// immediately, and already-cooled entries are passed over when
		// advancing.
		if newAPIError != nil && len(modelMappingQueue) > 0 && !disabledNow && !types.IsSkipRetryError(newAPIError) {
			if queueAttemptIndex < modelMappingQueue[queueEntryIndex].Retry &&
				!service.ChannelInErrorCooldown(channel.Id, modelMappingQueue[queueEntryIndex].UpstreamModel) {
				queueAttemptIndex++
				retrySameChannel = true
				continue
			}
			if next := helper.FirstHealthyMappingQueueEntry(channel.Id, modelMappingQueue, queueEntryIndex+1); next != -1 {
				queueEntryIndex = next
				queueAttemptIndex = 0
				retrySameChannel = true
				continue
			}
		}

		retrySameChannel = types.IsEmptyResponseRetryError(newAPIError) && helper.EmptyResponseRetryInPlaceEnabled(relayInfo)

		forcedRetry := !retrySameChannel && service.ShouldRetryChannelError(newAPIError, &channelSettings)
		forcedBudget := retryParam.GetRetry() >= model.CurrentRequestPolicy().Routing.RetryTimes &&
			channelForcedRetries < model.CurrentRequestPolicy().Routing.RetryTimes
		if !service.ShouldRetryRelayError(c, newAPIError, model.CurrentRequestPolicy().Routing.RetryTimes-retryParam.GetRetry(), &channelSettings) {
			break
		}
		if len(modelMappingQueue) > 0 {
			continue
		}
		// A forced retry may grant attempts beyond the global budget; the next
		// failure re-evaluates the rule from scratch.
		channelForcedAttempt = forcedRetry && forcedBudget
		if channelForcedAttempt {
			channelForcedRetries++
		}
	}

	useChannel := c.GetStringSlice("use_channel")
	if len(useChannel) > 1 {
		retryLogStr := fmt.Sprintf("重试：%s", strings.Trim(strings.Join(strings.Fields(fmt.Sprint(useChannel)), "->"), "[]"))
		logger.LogInfo(c, retryLogStr)
	}
	if newAPIError != nil && autoDisabledError != nil {
		// This request triggered a channel auto-disable based on the real
		// upstream response: answer downstream with 502 carrying that real
		// upstream error payload instead of the last attempt's own status.
		disabledErr := *autoDisabledError
		disabledErr.StatusCode = http.StatusBadGateway
		newAPIError = &disabledErr
	}
}

// CountClaudeTokens implements Anthropic's token-counting utility endpoint.
// It deliberately skips upstream generation and billing; callers use this
// endpoint to size prompts before creating a Message.
func CountClaudeTokens(c *gin.Context) {
	request, err := helper.GetAndValidateClaudeRequest(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"type": "error",
			"error": gin.H{
				"type":    "invalid_request_error",
				"message": common.MessageWithRequestId(err.Error(), c.GetString(common.RequestIdKey)),
			},
		})
		return
	}

	info := relaycommon.GenRelayInfoClaude(c, request)
	inputTokens, err := service.CountRequestToken(c, request.GetTokenCountMeta(), info)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"type": "error",
			"error": gin.H{
				"type":    "api_error",
				"message": common.MessageWithRequestId(err.Error(), c.GetString(common.RequestIdKey)),
			},
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{"input_tokens": inputTokens})
}

var upgrader = websocket.Upgrader{
	Subprotocols: []string{"realtime", "responses"}, // WS 握手支持的协议，如果有使用 Sec-WebSocket-Protocol，则必须在此声明对应的 Protocol
	CheckOrigin: func(r *http.Request) bool {
		return true // 允许跨域
	},
}

func getChannel(c *gin.Context, info *relaycommon.RelayInfo, retryParam *service.RetryParam) (*model.Channel, *types.NewAPIError) {
	if info.ChannelMeta == nil {
		// The distributor already selected the channel and setup its context;
		// attempt 0 reuses that result instead of selecting a second time.
		if selected, ok := common.GetContextKeyType[*model.Channel](c, constant.ContextKeySelectedChannel); ok && selected != nil {
			// For an auto-group token the distributor resolved the concrete
			// group (ContextKeyAutoGroup); other pools are settled by the
			// billing group info.UsingGroup.
			attemptGroup := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
			if autoGroup := common.GetContextKeyString(c, constant.ContextKeyAutoGroup); autoGroup != "" {
				attemptGroup = autoGroup
			} else if info.UsingGroup != "" {
				attemptGroup = info.UsingGroup
			}
			service.BeginChannelAttempt(c, selected, attemptGroup)
			return selected, nil
		}
		autoBan := c.GetBool("auto_ban")
		autoBanInt := 1
		if !autoBan {
			autoBanInt = 0
		}
		channel := &model.Channel{
			Id:      c.GetInt("channel_id"),
			Type:    c.GetInt("channel_type"),
			Name:    c.GetString("channel_name"),
			AutoBan: &autoBanInt,
		}
		service.BeginChannelAttempt(c, channel, info.UsingGroup)
		return channel, nil
	}
	channel, selectGroup, err := service.CacheGetRandomSatisfiedChannel(retryParam)
	if err != nil {
		if errors.Is(err, model.ErrUserChannelsExhausted) {
			// All remaining candidate channels are excluded for this user; the
			// request cannot be served, so echo the episode's first failure.
			// That text is upstream-provided and rides out under the local
			// ErrorCodeGetChannelFailed code, which the standardization allowlist
			// keeps verbatim, so pin the fixed phrasing here instead. Err stays
			// verbatim for this request's log.
			if _, message, ok := service.FirstUserChannelFailure(c.GetInt("id")); ok {
				echoed := types.NewError(
					errors.New(message),
					types.ErrorCodeGetChannelFailed,
					types.ErrOptionWithStatusCode(http.StatusBadGateway),
					types.ErrOptionWithSkipRetry(),
				)
				if service.ShouldSanitizeUpstreamForClient(c) {
					echoed.SetClientMessage(service.StandardUpstreamMessage(c, echoed.StatusCode))
				}
				return nil, echoed
			}
		}
		return nil, types.NewError(fmt.Errorf("获取分组 %s 下模型 %s 的可用渠道失败（retry）: %s", selectGroup, info.OriginModelName, err.Error()), types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry())
	}
	if channel == nil {
		return nil, types.NewError(fmt.Errorf("分组 %s 下模型 %s 的可用渠道不存在（retry）", selectGroup, info.OriginModelName), types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry())
	}

	info.PriceData.GroupRatioInfo = helper.HandleGroupRatio(c, info)

	service.BeginChannelAttempt(c, channel, selectGroup)
	newAPIError := middleware.SetupContextForSelectedChannel(c, channel, info.OriginModelName)
	if newAPIError != nil {
		return nil, newAPIError
	}
	return channel, nil
}

func RelayMidjourney(c *gin.Context) {
	policy := service.RequestPolicy(c)
	defer func() {
		if policy.Attempts > 0 && !policy.Successful {
			service.RecordRequestPolicyTermination(c, types.NewErrorWithStatusCode(errors.New("Midjourney submission failed"), types.ErrorCodeBadResponseStatusCode, http.StatusBadGateway, types.ErrOptionWithSkipRetry()))
		}
	}()
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatMjProxy, nil, nil)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"description": fmt.Sprintf("failed to generate relay info: %s", err.Error()),
			"type":        "upstream_error",
			"code":        4,
		})
		return
	}

	var mjErr *taskdto.MidjourneyResponse
	switch relayInfo.RelayMode {
	case relayconstant.RelayModeMidjourneyNotify:
		mjErr = relay.RelayMidjourneyNotify(c)
	case relayconstant.RelayModeMidjourneyTaskFetch, relayconstant.RelayModeMidjourneyTaskFetchByCondition:
		mjErr = relay.RelayMidjourneyTask(c, relayInfo.RelayMode)
	case relayconstant.RelayModeMidjourneyTaskImageSeed:
		mjErr = relay.RelayMidjourneyTaskImageSeed(c)
	case relayconstant.RelayModeSwapFace:
		mjErr = relay.RelaySwapFace(c, relayInfo)
	default:
		mjErr = relay.RelayMidjourneySubmit(c, relayInfo)
	}
	//err = relayMidjourneySubmit(c, relayMode)
	log.Println(mjErr)
	if mjErr != nil {
		policy.Successful = false
		statusCode := http.StatusBadRequest
		if mjErr.Code == 30 {
			mjErr.Result = "当前分组负载已饱和，请稍后再试，或升级账户以提升服务质量。"
			statusCode = http.StatusTooManyRequests
		}
		verbatimDescription := fmt.Sprintf("%s %s", mjErr.Description, mjErr.Result)
		clientDescription := verbatimDescription
		// Code 30 is our own saturation notice (no upstream text); every other
		// failure may carry the upstream body verbatim in Description/Result, so
		// standardize the client-facing text while keeping the machine-readable
		// code. The verbatim text stays in the log below.
		if mjErr.Code != 30 && service.ShouldSanitizeUpstreamForClient(c) {
			clientDescription = service.StandardUpstreamMessage(c, statusCode)
		}
		c.JSON(statusCode, gin.H{
			"description": clientDescription,
			"type":        "upstream_error",
			"code":        mjErr.Code,
		})
		channelId := c.GetInt("channel_id")
		logger.LogError(c, fmt.Sprintf("relay error (channel #%d, status code %d): %s", channelId, statusCode, verbatimDescription))
	}
}

func RelayNotImplemented(c *gin.Context) {
	err := types.OpenAIError{
		Message: "API not implemented",
		Type:    "new_api_error",
		Param:   "",
		Code:    "api_not_implemented",
	}
	c.JSON(http.StatusNotImplemented, gin.H{
		"error": err,
	})
}

func RelayNotFound(c *gin.Context) {
	// The web fallback may already have applied static-asset cache headers.
	// A missing API or asset can appear after an upgrade; never cache its 404.
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate, private, max-age=0")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")
	err := types.OpenAIError{
		Message: fmt.Sprintf("Invalid URL (%s %s)", c.Request.Method, c.Request.URL.Path),
		Type:    "invalid_request_error",
		Param:   "",
		Code:    "",
	}
	c.JSON(http.StatusNotFound, gin.H{
		"error": err,
	})
}

// RelayTaskPluginEndpoint keeps unclaimed shared-endpoint traffic on its
// existing handler while claimed requests enter the generation-pinned
// host-owned protocol bridge.
func RelayTaskPluginEndpoint(c *gin.Context, fallback gin.HandlerFunc) {
	pinnedValue, exists := c.Get(pluginruntime.ContextKeyPinnedEndpoint)
	if !exists {
		fallback(c)
		return
	}
	pinned, ok := pinnedValue.(pluginruntime.PinnedEndpoint)
	if !ok || pinned.Plugin == nil || pinned.Generation == nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": gin.H{
				"message": "Task protocol request failed",
				"type":    "new_api_error",
				"code":    "task_protocol_error",
			},
		})
		return
	}
	switch pinned.Protocol {
	case "openai_responses":
		serveTaskPluginProtocol(c, pinned, defaultPluginProtocolBridgeDeps())
	case pluginruntime.ProtocolOpenAIImage:
		serveTaskPluginImageProtocol(c, pinned, defaultPluginProtocolBridgeDeps())
	default:
		fallback(c)
	}
}

func RelayTaskFetch(c *gin.Context) {
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, &taskdto.TaskError{
			Code:       "gen_relay_info_failed",
			Message:    err.Error(),
			StatusCode: http.StatusInternalServerError,
		})
		return
	}
	if taskErr := relay.RelayTaskFetch(c, relayInfo.RelayMode); taskErr != nil {
		respondTaskError(c, taskErr)
	}
}

type taskSubmissionOutcome struct {
	Result    *relay.TaskSubmitResult
	Task      *model.Task
	RelayInfo *relaycommon.RelayInfo
}

func RelayTask(c *gin.Context) {
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
	if err != nil {
		respondTaskSubmissionError(c, &taskdto.TaskError{
			Code:       "gen_relay_info_failed",
			Message:    err.Error(),
			StatusCode: http.StatusInternalServerError,
		})
		return
	}
	if action := c.GetString("task_action"); action != "" {
		relayInfo.Action = action
	}

	if taskErr := relay.ResolveOriginTask(c, relayInfo); taskErr != nil {
		respondTaskSubmissionError(c, taskErr)
		return
	}
	if taskErr := relay.ApplyOriginTaskAffinity(c, relayInfo); taskErr != nil {
		respondTaskSubmissionError(c, taskErr)
		return
	}

	outcome, taskErr := executeTaskSubmission(c, relayInfo)
	if taskErr != nil {
		respondTaskSubmissionError(c, taskErr)
		return
	}
	presentTaskSubmission(c, outcome)
}

// executeTaskSubmission owns the retry, billing, and persistence lifecycle.
// It deliberately performs no client response writes so JSON and protocol
// presenters share the same durable task barrier. Its cancellation semantics
// come from c.Request.Context: native task endpoints use the client context,
// while the Responses bridge supplies an independently bounded context.
func executeTaskSubmission(c *gin.Context, relayInfo *relaycommon.RelayInfo) (*taskSubmissionOutcome, *taskdto.TaskError) {
	return executeTaskSubmissionWith(c, relayInfo, relay.RelayTaskSubmit)
}

type taskSubmitAttempt func(*gin.Context, *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *taskdto.TaskError)

func executeTaskSubmissionWith(
	c *gin.Context,
	relayInfo *relaycommon.RelayInfo,
	submit taskSubmitAttempt,
) (*taskSubmissionOutcome, *taskdto.TaskError) {
	policy := service.RequestPolicy(c)
	diagnostics := newTaskPluginSubmitDiagnostics(c)
	diagnostics.start(relayInfo)
	var result *relay.TaskSubmitResult
	var taskErr *taskdto.TaskError
	durable := false
	stage := "start"
	defer func() {
		if !durable && relayInfo.Billing != nil {
			diagnostics.refund(stage)
			relayInfo.Billing.Refund(c)
		}
	}()
	stage = "before_attempt"
	if requestErr := c.Request.Context().Err(); requestErr != nil {
		diagnostics.cancelled("before_attempt", 0)
		return nil, service.TaskErrorWrapperLocal(requestErr, "request_cancelled", http.StatusRequestTimeout)
	}

	retryParam := &service.RetryParam{
		Ctx:         c,
		TokenGroup:  relayInfo.TokenGroup,
		ModelName:   relayInfo.OriginModelName,
		RequestPath: c.Request.URL.Path,
		Retry:       common.GetPointer(0),
	}
	service.SetContextRetryParam(c, retryParam)
	// autoDisabledTaskErr keeps the real upstream error that triggered a
	// channel auto-disable during this submission, so the final failure can
	// be echoed downstream with 502.
	var autoDisabledTaskErr *taskdto.TaskError
	// Ordered model-mapping queue for the selected channel; entries are tried
	// in JSON order (with their own retry counts) before the normal
	// channel-switching logic takes over.
	var modelMappingQueue []helper.ModelMappingQueueEntry
	queueEntryIndex, queueAttemptIndex := 0, 0
	// queueChannelId tracks which channel the current queue and walk cursor
	// belong to; they persist across same-channel retries so a failed entry
	// advances instead of restarting from the top.
	queueChannelId := 0
	// attemptedOnce marks the very first upstream attempt of the request, the
	// only one that feeds the per-user channel breaker.
	attemptedOnce := false

	for ; retryParam.GetRetry() <= model.CurrentRequestPolicy().Routing.RetryTimes; retryParam.IncreaseRetry() {
		stage = "select_channel"
		if requestErr := c.Request.Context().Err(); requestErr != nil {
			diagnostics.cancelled("before_attempt", retryParam.GetRetry()+1)
			taskErr = service.TaskErrorWrapperLocal(requestErr, "request_cancelled", http.StatusRequestTimeout)
			break
		}
		var channel *model.Channel

		if lockedCh, ok := relayInfo.LockedChannel.(*model.Channel); ok && lockedCh != nil {
			channel = lockedCh
			policy.BeginAttempt(channel, relayInfo.UsingGroup)
			if retryParam.GetRetry() > 0 {
				if setupErr := middleware.SetupContextForSelectedChannel(c, channel, relayInfo.OriginModelName); setupErr != nil {
					taskErr = service.TaskErrorWrapperLocal(setupErr.Err, "setup_locked_channel_failed", http.StatusInternalServerError)
					break
				}
			}
		} else {
			var channelErr *types.NewAPIError
			channel, channelErr = getChannel(c, relayInfo, retryParam)
			if channelErr != nil {
				if retryParam.Attempted() && taskErr != nil {
					// Every remaining candidate was already attempted; keep the
					// last real submission error as the terminal result.
					logger.LogDebug(c, "no untried candidate remains, keeping the last task error")
					break
				}
				logger.LogError(c, channelErr.Error())
				taskErr = service.TaskErrorWrapperLocal(channelErr.Err, "get_channel_failed", channelErr.StatusCode)
				// getChannel pins fixed phrasing when the error text came from
				// upstream; the response must carry it, not the verbatim Err.
				if pinned := channelErr.GetClientMessage(); pinned != "" {
					taskErr.Message = pinned
				}
				break
			}
		}
		if queueChannelId != channel.Id {
			queueChannelId = channel.Id
			modelMappingQueue = helper.ResolveModelMappingQueue(common.GetContextKeyString(c, constant.ContextKeyChannelModelMapping), relayInfo.OriginModelName)
			queueEntryIndex, queueAttemptIndex = 0, 0
			// Start on the first mapping-queue entry not in per-(channel, model)
			// cooldown; stay on 0 when every entry is cooled (fail-open).
			if idx := helper.FirstHealthyMappingQueueEntry(channel.Id, modelMappingQueue, 0); idx >= 0 {
				queueEntryIndex = idx
			}
		}
		service.ApplyMultimodalFallbackModel(c, relayInfo)
		diagnostics.attempt(retryParam.GetRetry()+1, channel, relayInfo.LockedChannel != nil)

		service.AppendUsedChannel(c, channel.Id)
		retryParam.MarkAttemptStarted()
		retryParam.MarkAttempt(channel)
		bodyStorage, bodyErr := common.GetBodyStorage(c)
		if bodyErr != nil {
			stage = "read_body"
			if common.IsRequestBodyTooLargeError(bodyErr) || errors.Is(bodyErr, common.ErrRequestBodyTooLarge) {
				taskErr = service.TaskErrorWrapperLocal(bodyErr, "read_request_body_failed", http.StatusRequestEntityTooLarge)
			} else {
				taskErr = service.TaskErrorWrapperLocal(bodyErr, "read_request_body_failed", http.StatusBadRequest)
			}
			break
		}
		c.Request.Body = io.NopCloser(bodyStorage)

		if len(modelMappingQueue) > 0 {
			common.SetContextKey(c, constant.ContextKeyChannelModelMappingQueue, modelMappingQueue[queueEntryIndex].UpstreamModel)
		} else {
			common.SetContextKey(c, constant.ContextKeyChannelModelMappingQueue, "")
		}

		stage = "submit"
		result, taskErr = submit(c, relayInfo)
		if requestErr := c.Request.Context().Err(); requestErr != nil {
			diagnostics.cancelled("after_submit", retryParam.GetRetry()+1)
			taskErr = service.TaskErrorWrapperLocal(requestErr, "request_cancelled", http.StatusRequestTimeout)
			break
		}
		// Every real upstream attempt feeds the per-(channel, model) cooldown
		// breaker under the upstream model this attempt actually used (the
		// mapping-queue entry when one is configured), so a bad mapped model
		// cools down on its own; local failures never reached the upstream and
		// do not count.
		if taskErr == nil || !taskErr.LocalError {
			attemptedModel := relayInfo.OriginModelName
			if len(modelMappingQueue) > 0 {
				attemptedModel = modelMappingQueue[queueEntryIndex].UpstreamModel
			}
			service.RecordChannelAttemptOutcome(channel.Id, attemptedModel, taskErr != nil)
			// Local errors (body read, cancellation) never reached the upstream,
			// so they leave the channel error page unchanged; real upstream
			// failures replace the pair's entry and a success clears it.
			if taskErr == nil {
				service.ClearChannelAttemptFailure(channel.Id, attemptedModel)
			} else if !taskErr.LocalError {
				service.RecordChannelAttemptFailure(c, channel.Id, attemptedModel, relayInfo.OriginModelName, service.ChannelAttemptError{
					ErrorCode:  taskErr.Code,
					StatusCode: taskErr.StatusCode,
					Message:    common.MaskSensitiveInfo(taskErr.Message),
				})
			}
			// A model the upstream no longer serves gets a much longer skip;
			// single-entry mappings also cover the requested name so channel
			// selection avoids the pair outright.
			if taskErr != nil {
				classified := types.NewErrorWithStatusCode(errors.New(taskErr.Message), types.ErrorCode(taskErr.Code), taskErr.StatusCode)
				if types.IsModelMissingError(classified) {
					missingModels := []string{attemptedModel}
					if len(modelMappingQueue) <= 1 && attemptedModel != relayInfo.OriginModelName {
						missingModels = append(missingModels, relayInfo.OriginModelName)
					}
					service.RecordChannelModelMissing(channel.Id, missingModels...)
				}
			}
		}
		// The first attempt is the user's real request; only upstream failures
		// of that attempt feed the user breaker (local errors are not the
		// channel's fault, and gateway-side retries are not recorded).
		if !attemptedOnce && channel != nil && relayInfo.LockedChannel == nil {
			attemptedOnce = true
			if userId := c.GetInt("id"); userId > 0 {
				switch {
				case taskErr == nil:
					service.ResetUserChannelFailures(userId, channel.Id)
				case !taskErr.LocalError:
					service.RecordUserChannelFailure(userId, channel.Id, taskErr.Code, taskErr.Message)
				}
			}
		}
		if taskErr == nil {
			diagnostics.attemptSucceeded(retryParam.GetRetry()+1, result)
			break
		}

		disabledNow := false
		taskAPIError := taskSubmissionAPIError(taskErr)
		relayInfo.LastError = taskAPIError
		decision := decideTaskRetry(c, taskErr, model.CurrentRequestPolicy().Routing.RetryTimes-retryParam.GetRetry())
		service.RecordPolicyFailure(c, channel.Id, taskAPIError, decision)
		if !taskErr.LocalError {
			channelSettings := channel.GetOtherSettings()
			disabledNow = service.ProcessChannelError(c,
				*types.NewChannelError(channel.Id, channel.Type, channel.Name, channel.ChannelInfo.IsMultiKey,
					common.GetContextKeyString(c, constant.ContextKeyChannelKey), channel.GetAutoBan()),
				taskAPIError,
				&channelSettings, true, relayInfo)
			if disabledNow {
				autoDisabledTaskErr = taskErr
			}
		}

		// A failed mapping-queue entry moves to the next one on the same
		// channel; every attempt shares the request retry budget. Once the
		// queue is exhausted the original retry logic resumes. An entry that
		// just entered cooldown is abandoned immediately, and already-cooled
		// entries are passed over when advancing.
		if !taskErr.LocalError && len(modelMappingQueue) > 0 && !disabledNow {
			if queueAttemptIndex < modelMappingQueue[queueEntryIndex].Retry &&
				!service.ChannelInErrorCooldown(channel.Id, modelMappingQueue[queueEntryIndex].UpstreamModel) {
				queueAttemptIndex++
				continue
			}
			if next := helper.FirstHealthyMappingQueueEntry(channel.Id, modelMappingQueue, queueEntryIndex+1); next != -1 {
				queueEntryIndex = next
				queueAttemptIndex = 0
				continue
			}
		}

		willRetry := decision.Action == "retry"
		diagnostics.attemptFailed(retryParam.GetRetry()+1, channel, taskErr, willRetry)
		if !willRetry {
			break
		}
	}

	useChannel := c.GetStringSlice("use_channel")
	if len(useChannel) > 1 {
		retryLogStr := fmt.Sprintf("重试：%s", strings.Trim(strings.Join(strings.Fields(fmt.Sprint(useChannel)), "->"), "[]"))
		logger.LogInfo(c, retryLogStr)
	}

	if taskErr != nil {
		if autoDisabledTaskErr != nil {
			// The submission triggered a channel auto-disable from a real
			// upstream response: answer downstream with 502 carrying that
			// real upstream error payload.
			taskErr.StatusCode = http.StatusBadGateway
			taskErr.Code = autoDisabledTaskErr.Code
			taskErr.Message = autoDisabledTaskErr.Message
		}
		diagnostics.failed(stage, "task_error", taskErr, false)
		return nil, taskErr
	}
	if result == nil {
		taskErr = service.TaskErrorWrapperLocal(errors.New("task submission returned no result"), "task_submit_failed", http.StatusInternalServerError)
		diagnostics.failed("submit", "missing_result", taskErr, false)
		return nil, taskErr
	}
	if requestErr := c.Request.Context().Err(); requestErr != nil {
		diagnostics.cancelled("before_reserve", retryParam.GetRetry()+1)
		return nil, service.TaskErrorWrapperLocal(requestErr, "request_cancelled", http.StatusRequestTimeout)
	}

	// Reserve any submit-time upward billing adjustment before persistence.
	// This keeps insertion failures fully refundable while ensuring settlement
	// after the barrier normally has a zero positive delta.
	if relayInfo.Billing != nil {
		stage = "reserve"
		diagnostics.reserve("reserve_start", result.Quota)
		if reserveErr := relayInfo.Billing.Reserve(result.Quota); reserveErr != nil {
			common.SysError("reserve adjusted task billing error: " + reserveErr.Error())
			taskErr = service.TaskErrorWrapperLocal(errors.New("insufficient quota for adjusted task cost"), string(types.ErrorCodeInsufficientUserQuota), http.StatusForbidden)
			diagnostics.failed("reserve", "insufficient_quota", taskErr, false)
			return nil, taskErr
		}
		diagnostics.reserve("reserve_complete", result.Quota)
	}
	if requestErr := c.Request.Context().Err(); requestErr != nil {
		diagnostics.cancelled("before_insert", retryParam.GetRetry()+1)
		return nil, service.TaskErrorWrapperLocal(requestErr, "request_cancelled", http.StatusRequestTimeout)
	}

	stage = "insert"
	task := model.InitTask(result.Platform, relayInfo)
	task.PrivateData.Execution = service.TaskExecutionSnapshotFromContext(c)
	task.PrivateData.UpstreamTaskID = result.UpstreamTaskID
	task.PrivateData.BillingSource = relayInfo.BillingSource
	task.PrivateData.SubscriptionId = relayInfo.SubscriptionId
	task.PrivateData.SubscriptionLimitRefs = relayInfo.SubscriptionLimitRefs
	task.PrivateData.TokenId = relayInfo.TokenId
	task.PrivateData.NodeName = common.NodeName
	task.PrivateData.BillingContext = &model.TaskBillingContext{
		ModelPrice:      relayInfo.PriceData.ModelPrice,
		GroupRatio:      relayInfo.PriceData.GroupRatioInfo.GroupRatio,
		ModelRatio:      relayInfo.PriceData.ModelRatio,
		OtherRatios:     relayInfo.PriceData.OtherRatios(),
		OriginModelName: relayInfo.OriginModelName,
		PerCallBilling:  common.StringsContains(constant.TaskPricePatches, relayInfo.OriginModelName) || relayInfo.PriceData.UsePrice,
		TieredSnapshot:  relayInfo.TieredBillingSnapshot,
	}
	task.Quota = result.Quota
	task.Data = result.TaskData
	if len(result.PluginState) > 0 {
		task.PrivateData.PluginState = result.PluginState
	}
	task.Action = relayInfo.Action
	if immediate := result.Immediate; immediate != nil {
		task.Status = model.TaskStatus(immediate.Status)
		task.Progress = immediate.Progress
		if immediate.Status == model.TaskStatusSuccess || immediate.Status == model.TaskStatusFailure {
			task.FinishTime = time.Now().Unix()
		}
		if immediate.Status == model.TaskStatusFailure {
			task.FailReason = immediate.Reason
		}
		if immediate.Url != "" {
			task.PrivateData.ResultURL = immediate.Url
		} else if immediate.Status == model.TaskStatusSuccess {
			task.PrivateData.ResultURL = taskcommon.BuildProxyURL(task.TaskID)
		}
	}
	// A native submit route may declare retainResult: false. It applies only
	// to immediate terminal results: the client receives the complete response
	// once, the upstream snapshot is never persisted, and the task is not
	// retrievable afterwards. An asynchronous result on such a route keeps its
	// snapshot because polling and retrieval need it. The OpenAI Images
	// protocol delivers its images inline in the same HTTP response, so its
	// immediate results follow the same rule; an asynchronous image task is
	// expected there and is polled inside the request.
	var insertOmits []string
	immediateTerminal := result.Immediate != nil && (result.Immediate.Status == model.TaskStatusSuccess || result.Immediate.Status == model.TaskStatusFailure)
	if pinnedValue, exists := c.Get(pluginruntime.ContextKeyPinnedRoute); exists {
		pinned, ok := pinnedValue.(pluginruntime.PinnedRoute)
		if ok && pinned.Route.RetainResult != nil && !*pinned.Route.RetainResult {
			if immediateTerminal {
				task.PrivateData.ResultDiscarded = true
				insertOmits = append(insertOmits, "data")
			} else {
				logger.LogWarn(c, fmt.Sprintf("task plugin route %s %s declares retainResult: false but returned an asynchronous result; retaining task %s", pinned.Route.Method, pinned.Route.Path, task.TaskID))
			}
		}
	}
	if pinnedValue, exists := c.Get(pluginruntime.ContextKeyPinnedEndpoint); exists && immediateTerminal {
		if pinned, ok := pinnedValue.(pluginruntime.PinnedEndpoint); ok && pinned.Protocol == pluginruntime.ProtocolOpenAIImage {
			task.PrivateData.ResultDiscarded = true
			insertOmits = append(insertOmits, "data")
		}
	}
	diagnostics.insertStart(task)
	if insertErr := task.InsertWithContext(c.Request.Context(), insertOmits...); insertErr != nil {
		common.SysError("insert task error: " + insertErr.Error())
		taskErr = service.TaskErrorWrapperLocal(errors.New("failed to persist task"), "task_insert_failed", http.StatusInternalServerError)
		diagnostics.failed("insert", "database_error", taskErr, false)
		return nil, taskErr
	}
	durable = true
	stage = "settle"
	diagnostics.durable(task)
	diagnostics.settleStart(task, result.Quota)

	if settleErr := service.SettleBilling(c, relayInfo, result.Quota); settleErr != nil {
		common.SysError("settle task billing error: " + settleErr.Error())
		taskErr = service.TaskErrorWrapperLocal(errors.New("failed to settle task billing"), "task_billing_settlement_failed", http.StatusInternalServerError)
		diagnostics.failed("settle", "billing_error", taskErr, true)
		return nil, taskErr
	}
	if task.Status != model.TaskStatusFailure {
		service.MarkRequestPolicySuccess(c, nil)
	} else {
		policy.AddEvent(service.PolicyEvent{Decision: service.PolicyDecision{Action: "stop", Reason: "task_failed", Source: "upstream"}})
	}
	service.LogTaskConsumption(c, relayInfo, task)
	diagnostics.complete(task, result.Quota)

	return &taskSubmissionOutcome{Result: result, Task: task, RelayInfo: relayInfo}, nil
}

func presentTaskSubmission(c *gin.Context, outcome *taskSubmissionOutcome) {
	diagnostics := newTaskPluginSubmitDiagnostics(c)
	otherRatios := outcome.RelayInfo.PriceData.OtherRatios()
	if otherRatios == nil {
		otherRatios = map[string]float64{}
	}
	if ratiosJSON, err := common.Marshal(otherRatios); err == nil {
		c.Header("X-New-Api-Other-Ratios", string(ratiosJSON))
	}
	if pinnedValue, exists := c.Get(pluginruntime.ContextKeyPinnedRoute); exists {
		if pinned, ok := pinnedValue.(pluginruntime.PinnedRoute); ok && pinned.Plugin != nil && pinned.Route.Render != "" {
			view, err := service.BuildTaskPluginView(outcome.Task)
			requestValue, _ := c.Get(pluginruntime.ContextKeyRouteRequest)
			requestContext, _ := requestValue.(pluginruntime.RouteRequestContext)
			if err == nil {
				viewValue, valueErr := taskPluginProtocolJSONValue(view)
				if valueErr == nil {
					if body, callErr := pinned.Plugin.Engine.CallPath(c.Request.Context(), "native", []string{pinned.Route.Render}, requestContext.JSValue(), viewValue); callErr == nil {
						diagnostics.present(outcome.Task, "native_presenter")
						c.JSON(http.StatusOK, body)
						return
					} else {
						logger.LogError(c, "task plugin native submit presenter failed: "+callErr.Error())
					}
				} else {
					logger.LogError(c, "encode task plugin native submit view failed: "+valueErr.Error())
				}
			} else {
				logger.LogError(c, "build task plugin native submit view failed: "+err.Error())
			}
		}
	}
	if pinnedValue, exists := c.Get(pluginruntime.ContextKeyPinnedEndpoint); exists {
		if pinned, ok := pinnedValue.(pluginruntime.PinnedEndpoint); ok && pinned.Protocol == "openai_video" && pinned.Operation.Name == "create" {
			diagnostics.present(outcome.Task, "openai_video_create")
			c.JSON(http.StatusOK, outcome.Task.ToOpenAIVideo())
			return
		}
	}
	createdAt := outcome.Task.CreatedAt
	if createdAt == 0 {
		createdAt = outcome.Task.SubmitTime
	}
	diagnostics.present(outcome.Task, "host_fallback")
	c.JSON(http.StatusOK, map[string]any{
		"id":         outcome.Task.TaskID,
		"task_id":    outcome.Task.TaskID,
		"status":     "queued",
		"model":      outcome.RelayInfo.OriginModelName,
		"created_at": createdAt,
	})
}

func respondTaskSubmissionError(c *gin.Context, taskErr *taskdto.TaskError) {
	service.RecordRequestPolicyTermination(c, taskSubmissionAPIError(taskErr))
	newTaskPluginSubmitDiagnostics(c).presentError(taskErr)
	if middleware.RespondTaskPluginError(c, taskErr) {
		return
	}
	respondTaskError(c, taskErr)
}

// respondTaskError 统一输出 Task 错误响应（含 429 限流提示改写与上游报错标准话术）
func respondTaskError(c *gin.Context, taskErr *taskdto.TaskError) {
	// Standardize upstream-origin failures (feature-gated, non-admin) before
	// rendering; the verbatim Message stays in taskErr.Error/logs. When it
	// applies, the status-code phrasing already covers 429, so skip the legacy
	// override below.
	if !service.StandardizeUpstreamTaskError(c, taskErr) {
		if taskErr.StatusCode == http.StatusTooManyRequests {
			taskErr.Message = "当前分组上游负载已饱和，请稍后再试"
		}
	}
	c.JSON(taskErr.StatusCode, taskErr)
}

// taskSubmissionAPIError adapts a task error for the shared relay error paths.
// TaskError.Error is nil for many local rejections, so fall back to the message.
func taskSubmissionAPIError(taskErr *taskdto.TaskError) *types.NewAPIError {
	err := taskErr.Error
	if err == nil {
		err = errors.New(taskErr.Message)
	}
	return types.NewOpenAIError(err, types.ErrorCodeBadResponseStatusCode, taskErr.StatusCode)
}

// decideTaskRetry is the retry decision for task submissions. Constraint stops
// (session binding, channel pin, attempt budget) come from the shared relay
// policy so every transport answers them identically; the remaining status
// handling follows the task upstream's own vocabulary, where an unrecognised
// status is worth another channel.
func decideTaskRetry(c *gin.Context, taskErr *taskdto.TaskError, retryTimes int) service.PolicyDecision {
	if taskErr == nil {
		return service.PolicyDecision{Action: "stop", Reason: "request_completed", Source: "system"}
	}
	if taskErr.NoRetry {
		return service.PolicyDecision{Action: "stop", Reason: "task_accepted", Source: "system"}
	}
	stop := service.PolicyDecision{Action: "stop", Source: "system"}
	retry := service.PolicyDecision{Action: "retry", Reason: "retry_status_matched", Source: "system"}
	decision := service.DecideRelayRetry(c, taskSubmissionAPIError(taskErr), retryTimes, nil)
	switch decision.Reason {
	case "strict_session", "pinned_channel", "attempt_budget_exhausted":
		return decision
	}
	switch {
	case taskErr.StatusCode == http.StatusTooManyRequests, taskErr.StatusCode == 307:
		// The upstream answered but asked the client to come back later; a 429
		// the operator excluded from retries is honoured first.
		if operation_setting.IsAlwaysSkipRetryStatusCode(taskErr.StatusCode) {
			stop.Reason = "system_retry_exclusion"
			break
		}
		return retry
	case taskErr.StatusCode/100 == 5:
		if operation_setting.IsAlwaysSkipRetryStatusCode(taskErr.StatusCode) {
			stop.Reason = "system_retry_exclusion"
			break
		}
		return retry
	case taskErr.StatusCode == http.StatusBadRequest, taskErr.StatusCode == 408:
		// azure 的超时以 408 返回，重试没有意义。
		stop.Reason = "status_not_retryable"
	case taskErr.LocalError:
		// A local 5xx (an empty upstream or adaptor response) is still worth
		// another channel; only other local rejections stop here.
		stop.Reason = "local_rejection"
	case taskErr.StatusCode/100 == 2:
		stop.Reason = "system_retry_exclusion"
	default:
		return retry
	}
	return stop
}
