/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Login_Request_ExpiredInputs */

const en_error_login_request_expired = /** @type {(inputs: Error_Login_Request_ExpiredInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`That login request has expired. Run the login command again in your terminal to get a fresh link.`)
};

const en_xa2_error_login_request_expired = /** @type {(inputs: Error_Login_Request_ExpiredInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥàť łòĝìñ ŕèɋùèšť ĥàš èҳþìŕèð. Ŕùñ ťĥè łòĝìñ çòɱɱàñð àĝàìñ ìñ ýòùŕ ťèŕɱìñàł ťò ĝèť à ƒŕèšĥ łìñķ. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz]`)
};

/**
* | output |
* | --- |
* | "That login request has expired. Run the login command again in your terminal to get a fresh link." |
*
* @param {Error_Login_Request_ExpiredInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_login_request_expired = /** @type {((inputs?: Error_Login_Request_ExpiredInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Login_Request_ExpiredInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_login_request_expired(inputs)
	return en_error_login_request_expired(inputs)
});