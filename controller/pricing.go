package controller

import (
	"maps"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

// publicPriceConfigured distinguishes an explicitly free model from the
// self-use ratio returned for an unconfigured model. The pricing snapshot
// resolves alias prices and blanks incompatible provider expressions.
func publicPriceConfigured(item model.Pricing) bool {
	if len(item.BillingPluginVariants) != 0 {
		for _, variant := range item.BillingPluginVariants {
			if variant.BillingMode == billing_setting.BillingModeTieredExpr {
				if strings.TrimSpace(variant.BillingExpr) != "" {
					return true
				}
			} else if explicitLegacyPrice(item.ModelName) {
				return true
			}
		}
		return false
	}
	if item.BillingMode == billing_setting.BillingModeTieredExpr {
		if strings.TrimSpace(item.BillingExpr) == "" {
			return false
		}
		_, err := billingexpr.CompileFromCache(item.BillingExpr)
		return err == nil
	}
	// A selected but empty expression overrides any saved legacy price.
	return billing_setting.GetBillingMode(item.ModelName) != billing_setting.BillingModeTieredExpr &&
		explicitLegacyPrice(item.ModelName)
}

func explicitLegacyPrice(name string) bool {
	_, priced := ratio_setting.GetModelPrice(name, false)
	return priced || ratio_setting.HasConfiguredModelRatio(name)
}

func filterPricingByUsableGroups(pricing []model.Pricing, usableGroup map[string]string) []model.Pricing {
	if len(pricing) == 0 {
		return pricing
	}
	if len(usableGroup) == 0 {
		return []model.Pricing{}
	}

	filtered := make([]model.Pricing, 0, len(pricing))
	for _, item := range pricing {
		if !publicPriceConfigured(item) {
			continue
		}
		if common.StringsContains(item.EnableGroup, "all") {
			filtered = append(filtered, item)
			continue
		}
		for _, group := range item.EnableGroup {
			if _, ok := usableGroup[group]; ok {
				filtered = append(filtered, item)
				break
			}
		}
	}
	return filtered
}

func GetPricing(c *gin.Context) {
	snapshot, err := model.GetPricingSnapshot()
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "Pricing temporarily unavailable"})
		return
	}
	userId, exists := c.Get("id")
	usableGroup := map[string]string{}
	groupRatio := map[string]float64{}
	maps.Copy(groupRatio, ratio_setting.GetGroupRatioCopy())
	var group string
	if exists {
		user, err := model.GetUserCache(userId.(int))
		if err == nil {
			group = user.Group
			for g := range groupRatio {
				ratio, ok := ratio_setting.GetGroupGroupRatio(group, g)
				if ok {
					groupRatio[g] = ratio
				}
			}
		}
	}

	usableGroup = service.GetUserUsableGroups(group)
	pricing := filterPricingByUsableGroups(snapshot.Models, usableGroup)
	// check groupRatio contains usableGroup
	for group := range ratio_setting.GetGroupRatioCopy() {
		if _, ok := usableGroup[group]; !ok {
			delete(groupRatio, group)
		}
	}

	c.JSON(200, gin.H{
		"success":            true,
		"data":               pricing,
		"vendors":            snapshot.Vendors,
		"group_ratio":        groupRatio,
		"usable_group":       usableGroup,
		"supported_endpoint": snapshot.Endpoints,
		"auto_groups":        service.GetUserAutoGroup(group),
		"pricing_version":    "a42d372ccf0b5dd13ecf71203521f9d2",
	})
}

func ResetModelRatio(c *gin.Context) {
	defaultStr := ratio_setting.DefaultModelRatio2JSONString()
	err := model.UpdateOption("ModelRatio", defaultStr)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	err = ratio_setting.UpdateModelRatioByJSONString(defaultStr)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccessT(c, "Model ratios reset", nil)
}
