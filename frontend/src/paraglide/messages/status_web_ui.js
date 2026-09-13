/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Status_Web_UiInputs */

const en_status_web_ui = /** @type {(inputs: Status_Web_UiInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Web UI`)
};

const en_xa2_status_web_ui = /** @type {(inputs: Status_Web_UiInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ŵèƀ ÙÌ ъеz]`)
};

/**
* | output |
* | --- |
* | "Web UI" |
*
* @param {Status_Web_UiInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_web_ui = /** @type {((inputs?: Status_Web_UiInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Status_Web_UiInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_status_web_ui(inputs)
	return en_status_web_ui(inputs)
});