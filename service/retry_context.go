package service

import "github.com/gin-gonic/gin"

const contextKeyRetryParam = "retry_param"

// SetContextRetryParam makes the request's retry state available to channel
// setup without copying its per-request tried-channel and tried-key maps.
func SetContextRetryParam(c *gin.Context, retry *RetryParam) {
	if c != nil && retry != nil {
		c.Set(contextKeyRetryParam, retry)
	}
}

// ContextRetryParam returns the request's retry state, when selection happens
// inside a retry loop.
func ContextRetryParam(c *gin.Context) *RetryParam {
	if c == nil {
		return nil
	}
	value, exists := c.Get(contextKeyRetryParam)
	if !exists {
		return nil
	}
	retry, _ := value.(*RetryParam)
	return retry
}
