/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_Credentials_DescriptionInputs */

const en_identities_credentials_description = /** @type {(inputs: Identities_Credentials_DescriptionInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Copy the client secret now. It is shown only this once; the server keeps a hash. If it is lost, rotate the identity to get a new one.`)
};

const en_xa2_identities_credentials_description = /** @type {(inputs: Identities_Credentials_DescriptionInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Çòþý ťĥè çłìèñť šèçŕèť ñòŵ. Ìť ìš šĥòŵñ òñłý ťĥìš òñçè; ťĥè šèŕѵèŕ ķèèþš à ĥàšĥ. Ìƒ ìť ìš łòšť, ŕòťàťè ťĥè ìðèñťìťý ťò ĝèť à ñèŵ òñè. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "Copy the client secret now. It is shown only this once; the server keeps a hash. If it is lost, rotate the identity to get a new one." |
*
* @param {Identities_Credentials_DescriptionInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_credentials_description = /** @type {((inputs?: Identities_Credentials_DescriptionInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Credentials_DescriptionInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_credentials_description(inputs)
	return en_identities_credentials_description(inputs)
});