/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Method_Not_AllowedInputs */

const en_error_method_not_allowed = /** @type {(inputs: Error_Method_Not_AllowedInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`That action is not allowed here.`)
};

const en_xa2_error_method_not_allowed = /** @type {(inputs: Error_Method_Not_AllowedInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥàť àçťìòñ ìš ñòť àłłòŵèð ĥèŕè. ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "That action is not allowed here." |
*
* @param {Error_Method_Not_AllowedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_method_not_allowed = /** @type {((inputs?: Error_Method_Not_AllowedInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Method_Not_AllowedInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_method_not_allowed(inputs)
	return en_error_method_not_allowed(inputs)
});