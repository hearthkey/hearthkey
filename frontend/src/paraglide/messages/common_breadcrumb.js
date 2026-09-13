/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Common_BreadcrumbInputs */

const en_common_breadcrumb = /** @type {(inputs: Common_BreadcrumbInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`breadcrumb`)
};

const en_xa2_common_breadcrumb = /** @type {(inputs: Common_BreadcrumbInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[ƀŕèàðçŕùɱƀ ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "breadcrumb" |
*
* @param {Common_BreadcrumbInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const common_breadcrumb = /** @type {((inputs?: Common_BreadcrumbInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Common_BreadcrumbInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_common_breadcrumb(inputs)
	return en_common_breadcrumb(inputs)
});