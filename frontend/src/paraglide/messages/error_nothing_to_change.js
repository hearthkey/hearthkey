/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Nothing_To_ChangeInputs */

const en_error_nothing_to_change = /** @type {(inputs: Error_Nothing_To_ChangeInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Nothing to change: give a name, allow patterns, or both.`)
};

const en_xa2_error_nothing_to_change = /** @type {(inputs: Error_Nothing_To_ChangeInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ñòťĥìñĝ ťò çĥàñĝè: ĝìѵè à ñàɱè, àłłòŵ þàťťèŕñš, òŕ ƀòťĥ. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Nothing to change: give a name, allow patterns, or both." |
*
* @param {Error_Nothing_To_ChangeInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_nothing_to_change = /** @type {((inputs?: Error_Nothing_To_ChangeInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Nothing_To_ChangeInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_nothing_to_change(inputs)
	return en_error_nothing_to_change(inputs)
});