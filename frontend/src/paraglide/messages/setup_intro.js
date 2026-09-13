/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Setup_IntroInputs */

const en_setup_intro = /** @type {(inputs: Setup_IntroInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`This server has no users yet. The first account is the administrator; there is no second role in this release.`)
};

const en_xa2_setup_intro = /** @type {(inputs: Setup_IntroInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥìš šèŕѵèŕ ĥàš ñò ùšèŕš ýèť. Ťĥè ƒìŕšť àççòùñť ìš ťĥè àðɱìñìšťŕàťòŕ; ťĥèŕè ìš ñò šèçòñð ŕòłè ìñ ťĥìš ŕèłèàšè. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "This server has no users yet. The first account is the administrator; there is no second role in this release." |
*
* @param {Setup_IntroInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const setup_intro = /** @type {((inputs?: Setup_IntroInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Setup_IntroInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_setup_intro(inputs)
	return en_setup_intro(inputs)
});