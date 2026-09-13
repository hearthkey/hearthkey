/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_User_Session_RequiredInputs */

const en_error_user_session_required = /** @type {(inputs: Error_User_Session_RequiredInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Only a signed-in person can do that.`)
};

const en_xa2_error_user_session_required = /** @type {(inputs: Error_User_Session_RequiredInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Òñłý à šìĝñèð-ìñ þèŕšòñ çàñ ðò ťĥàť. ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "Only a signed-in person can do that." |
*
* @param {Error_User_Session_RequiredInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_user_session_required = /** @type {((inputs?: Error_User_Session_RequiredInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_User_Session_RequiredInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_user_session_required(inputs)
	return en_error_user_session_required(inputs)
});