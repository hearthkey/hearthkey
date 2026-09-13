/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Route_Not_FoundInputs */

const en_error_route_not_found = /** @type {(inputs: Error_Route_Not_FoundInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`The server does not know that address.`)
};

const en_xa2_error_route_not_found = /** @type {(inputs: Error_Route_Not_FoundInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥè šèŕѵèŕ ðòèš ñòť ķñòŵ ťĥàť àððŕèšš. ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "The server does not know that address." |
*
* @param {Error_Route_Not_FoundInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_route_not_found = /** @type {((inputs?: Error_Route_Not_FoundInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Route_Not_FoundInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_route_not_found(inputs)
	return en_error_route_not_found(inputs)
});