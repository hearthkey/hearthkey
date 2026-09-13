/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ url: NonNullable<unknown> }} Status_Web_Ui_ExternalInputs */

const en_status_web_ui_external = /** @type {(inputs: Status_Web_Ui_ExternalInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`external at <code>${i?.url}</code>`)
};

const en_xa2_status_web_ui_external = /** @type {(inputs: Status_Web_Ui_ExternalInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[èҳťèŕñàł àť <code>${i?.url}</code> ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "external at <code>{url}</code>" |
*
* @param {Status_Web_Ui_ExternalInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_web_ui_external = /** @type {((inputs: Status_Web_Ui_ExternalInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Status_Web_Ui_ExternalInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_status_web_ui_external(inputs)
	return en_status_web_ui_external(inputs)
});