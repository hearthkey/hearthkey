/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_IntroInputs */

const en_identities_intro = /** @type {(inputs: Identities_IntroInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`A machine identity signs in with a client id and secret and can read the keys matching its allow patterns, and nothing else. <code>*</code> stands for any run of characters, including slashes.`)
};

const en_xa2_identities_intro = /** @type {(inputs: Identities_IntroInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[À ɱàçĥìñè ìðèñťìťý šìĝñš ìñ ŵìťĥ à çłìèñť ìð àñð šèçŕèť àñð çàñ ŕèàð ťĥè ķèýš ɱàťçĥìñĝ ìťš àłłòŵ þàťťèŕñš, àñð ñòťĥìñĝ èłšè. <code>*</code> šťàñðš ƒòŕ àñý ŕùñ òƒ çĥàŕàçťèŕš, ìñçłùðìñĝ šłàšĥèš. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz]`)
};

/**
* | output |
* | --- |
* | "A machine identity signs in with a client id and secret and can read the keys matching its allow patterns, and nothing else. <code>*</code> stands for any ru..." |
*
* @param {Identities_IntroInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_intro = /** @type {((inputs?: Identities_IntroInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_IntroInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_intro(inputs)
	return en_identities_intro(inputs)
});