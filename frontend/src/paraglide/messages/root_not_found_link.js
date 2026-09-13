/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Root_Not_Found_LinkInputs */

const en_root_not_found_link = /** @type {(inputs: Root_Not_Found_LinkInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Go to secrets`)
};

const en_xa2_root_not_found_link = /** @type {(inputs: Root_Not_Found_LinkInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ĝò ťò šèçŕèťš ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Go to secrets" |
*
* @param {Root_Not_Found_LinkInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const root_not_found_link = /** @type {((inputs?: Root_Not_Found_LinkInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Root_Not_Found_LinkInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_root_not_found_link(inputs)
	return en_root_not_found_link(inputs)
});